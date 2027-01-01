package config

import (
	"slices"
	"testing"
)

func TestLoadConfig_TrimsTopicsFromEnv(t *testing.T) {
	t.Setenv("MQTT_EXPORTER_MQTT_TOPICS", "sensor/#, device/+/status ,")

	cfg, err := LoadConfig("")
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"sensor/#", "device/+/status"}; !slices.Equal(cfg.MQTT.Topics, want) {
		t.Errorf("topics = %q, want %q", cfg.MQTT.Topics, want)
	}
}

func TestLoadConfig_BrokerScheme(t *testing.T) {
	for broker, valid := range map[string]bool{
		"localhost:1883":        true,
		"mqtt://localhost:1883": true,
		"mqtts://broker:8883":   true,
		"http://broker:1883":    false,
	} {
		t.Setenv("MQTT_EXPORTER_MQTT_BROKER", broker)

		if _, err := LoadConfig(""); (err == nil) != valid {
			t.Errorf("broker %q: err = %v, want valid = %v", broker, err, valid)
		}
	}
}
