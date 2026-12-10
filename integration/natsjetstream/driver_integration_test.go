// Package natsjetstream applies the shared integration contract to NATS JetStream.
package natsjetstream

import (
	"context"
	"testing"

	"goforj.dev/events/driver/natsjetstreamevents"
	"goforj.dev/events/eventscore"
	"goforj.dev/events/integration/scenario"
	"goforj.dev/events/integration/testenv"
)

// TestNATSJetStreamDriverIntegration runs the shared driver contract against JetStream.
func TestNATSJetStreamDriverIntegration(t *testing.T) {
	scenario.RunDriverContract(t, func(t testing.TB, ctx context.Context) eventscore.DriverAPI {
		t.Helper()

		env, err := testenv.StartNATSJetStream(ctx)
		if err != nil {
			t.Fatalf("StartNATSJetStream returned error: %v", err)
		}
		t.Cleanup(func() { _ = env.Container.Terminate(context.Background()) })

		driver, err := natsjetstreamevents.New(natsjetstreamevents.Config{URL: env.URL})
		if err != nil {
			t.Fatalf("natsjetstreamevents.New returned error: %v", err)
		}
		t.Cleanup(func() { _ = driver.Close() })

		return driver
	})
}
