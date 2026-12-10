// Package kafka applies the shared integration contract to Kafka.
package kafka

import (
	"context"
	"testing"

	"goforj.dev/events/driver/kafkaevents"
	"goforj.dev/events/eventscore"
	"goforj.dev/events/integration/scenario"
	"goforj.dev/events/integration/testenv"
)

// TestKafkaDriverIntegration runs the shared driver contract against the Kafka test broker.
func TestKafkaDriverIntegration(t *testing.T) {
	scenario.RunDriverContract(t, func(t testing.TB, ctx context.Context) eventscore.DriverAPI {
		t.Helper()

		env, err := testenv.StartKafka(ctx)
		if err != nil {
			t.Fatalf("StartKafka returned error: %v", err)
		}
		t.Cleanup(func() { _ = env.Container.Terminate(context.Background()) })

		driver, err := kafkaevents.New(kafkaevents.Config{Brokers: env.Brokers})
		if err != nil {
			t.Fatalf("kafkaevents.New returned error: %v", err)
		}
		t.Cleanup(func() { _ = driver.Close() })

		return driver
	})
}
