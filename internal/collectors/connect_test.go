package collectors

import (
	"context"
	"testing"
	"time"

	"github.com/d0ugal/mqtt-exporter/internal/config"
	"github.com/d0ugal/mqtt-exporter/internal/metrics"
	"github.com/d0ugal/promexporter/app"
	promexporter_metrics "github.com/d0ugal/promexporter/metrics"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// A broker that is down when the exporter starts must be reported as down, and
// must not stop the exporter shutting down.
func TestUnreachableBrokerIsReported(t *testing.T) {
	cfg := &config.Config{}
	cfg.MQTT.Broker = "127.0.0.1:1" // nothing listens here
	cfg.MQTT.ConnectTimeout.Duration = time.Second

	m := metrics.NewMQTTRegistry(promexporter_metrics.NewRegistry("mqtt-connect-test"))
	mc := NewMQTTCollector(cfg, m, app.New("test"))

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})

	go func() {
		mc.run(ctx)
		close(stopped)
	}()

	time.Sleep(1500 * time.Millisecond)

	if n := testutil.CollectAndCount(m.MQTTConnectionStatus); n != 1 {
		t.Errorf("connection status series = %d, want 1 reading 0", n)
	}

	if got := testutil.ToFloat64(m.MQTTConnectionErrors.WithLabelValues(cfg.MQTT.Broker, "connect")); got < 1 {
		t.Errorf("connect errors = %v, want at least 1", got)
	}

	cancel()

	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Error("collector did not stop when its context was cancelled")
	}
}
