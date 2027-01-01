package collectors

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/d0ugal/mqtt-exporter/internal/config"
	"github.com/d0ugal/mqtt-exporter/internal/metrics"
	"github.com/d0ugal/promexporter/app"
	promexporter_metrics "github.com/d0ugal/promexporter/metrics"
)

// acceptConnect is a broker that accepts one connection and nothing more.
func acceptConnect(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		buf := make([]byte, 1024)
		_, _ = conn.Read(buf)                    // CONNECT
		_, _ = conn.Write([]byte{0x20, 2, 0, 0}) // CONNACK, accepted
		_, _ = io.Copy(io.Discard, conn)
	}()

	return listener.Addr().String()
}

// The README's own examples use mqtt:// URLs, and the default broker is a
// tcp:// one.
func TestConnect_BrokerAddressForms(t *testing.T) {
	for _, prefix := range []string{"", "mqtt://", "tcp://"} {
		t.Run("prefix "+prefix, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.MQTT.Broker = prefix + acceptConnect(t)
			cfg.MQTT.ClientID = "test"
			cfg.MQTT.CleanSession = true
			cfg.MQTT.KeepAlive.Duration = time.Minute
			cfg.MQTT.ConnectTimeout.Duration = 2 * time.Second

			m := metrics.NewMQTTRegistry(promexporter_metrics.NewRegistry("broker_url_test"))
			mc := NewMQTTCollector(cfg, m, app.New("test"))

			if err := mc.connect(context.Background()); err != nil {
				t.Fatalf("connect to %s: %v", cfg.MQTT.Broker, err)
			}

			mc.client.Disconnect(0)
		})
	}
}
