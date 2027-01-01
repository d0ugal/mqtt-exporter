package collectors

import (
	"context"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/d0ugal/mqtt-exporter/internal/config"
	"github.com/d0ugal/mqtt-exporter/internal/metrics"
	"github.com/d0ugal/promexporter/app"
	promexporter_metrics "github.com/d0ugal/promexporter/metrics"
	"github.com/eclipse/paho.mqtt.golang/packets"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// startBroker runs a minimal broker that refuses topics starting with
// "secret". It returns its address and a count of accepted connections.
func startBroker(t *testing.T) (string, *atomic.Int32) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	connections := &atomic.Int32{}

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go serveBroker(conn, connections)
		}
	}()

	return listener.Addr().String(), connections
}

func serveBroker(conn net.Conn, connections *atomic.Int32) {
	defer func() { _ = conn.Close() }()

	for {
		packet, err := packets.ReadPacket(conn)
		if err != nil {
			return
		}

		switch p := packet.(type) {
		case *packets.ConnectPacket:
			connections.Add(1)

			_ = packets.NewControlPacket(packets.Connack).Write(conn)
		case *packets.SubscribePacket:
			ack := packets.NewControlPacket(packets.Suback).(*packets.SubackPacket)
			ack.MessageID = p.MessageID

			for i, topic := range p.Topics {
				code := p.Qoss[i]
				if strings.HasPrefix(topic, "secret") {
					code = 0x80
				}

				ack.ReturnCodes = append(ack.ReturnCodes, code)
			}

			_ = ack.Write(conn)
		}
	}
}

func runCollector(t *testing.T, topics ...string) (*MQTTCollector, *atomic.Int32) {
	t.Helper()

	address, connections := startBroker(t)

	cfg := &config.Config{}
	cfg.MQTT.Broker = address
	cfg.MQTT.ClientID = "test"
	cfg.MQTT.CleanSession = true
	cfg.MQTT.Topics = topics
	cfg.MQTT.KeepAlive.Duration = time.Minute
	cfg.MQTT.ConnectTimeout.Duration = 2 * time.Second

	m := metrics.NewMQTTRegistry(promexporter_metrics.NewRegistry("subscribe_test"))
	mc := NewMQTTCollector(cfg, m, app.New("test"))

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})

	go func() {
		mc.run(ctx)
		close(stopped)
	}()

	t.Cleanup(func() {
		cancel()
		<-stopped
	})

	time.Sleep(700 * time.Millisecond)

	return mc, connections
}

// A broker that refuses every topic leaves the exporter with nothing to
// report, which must be visible and must not turn into a reconnect storm.
func TestRun_AllSubscriptionsRefused(t *testing.T) {
	mc, connections := runCollector(t, "secret/#")
	broker := mc.config.MQTT.Broker

	if got := testutil.ToFloat64(mc.metrics.MQTTConnectionErrors.WithLabelValues(broker, "subscribe_refused")); got < 1 {
		t.Errorf("refused subscriptions = %v, want at least 1", got)
	}

	if got := testutil.ToFloat64(mc.metrics.MQTTConnectionStatus.WithLabelValues(broker)); got != 0 {
		t.Errorf("connection status = %v, want 0", got)
	}

	if got := connections.Load(); got != 1 {
		t.Errorf("connections in 0.7s = %d, want 1 followed by a delay", got)
	}
}

// One refused topic must not stop the others.
func TestRun_OneSubscriptionRefused(t *testing.T) {
	mc, connections := runCollector(t, "secret/#", "public/#")
	broker := mc.config.MQTT.Broker

	if got := testutil.ToFloat64(mc.metrics.MQTTConnectionErrors.WithLabelValues(broker, "subscribe_refused")); got != 1 {
		t.Errorf("refused subscriptions = %v, want 1", got)
	}

	if got := testutil.ToFloat64(mc.metrics.MQTTConnectionStatus.WithLabelValues(broker)); got != 1 {
		t.Errorf("connection status = %v, want 1", got)
	}

	if got := connections.Load(); got != 1 {
		t.Errorf("connections = %d, want 1", got)
	}
}
