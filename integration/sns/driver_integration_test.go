// Package sns applies the shared integration contract to Amazon SNS.
package sns

import (
	"context"
	"testing"

	"goforj.dev/events/driver/snsevents"
	"goforj.dev/events/eventscore"
	"goforj.dev/events/integration/scenario"
	"goforj.dev/events/integration/testenv"
)

// TestSNSDriverIntegration runs the shared driver contract against the SNS/SQS emulator.
func TestSNSDriverIntegration(t *testing.T) {
	scenario.RunDriverContract(t, func(t testing.TB, ctx context.Context) eventscore.DriverAPI {
		t.Helper()

		env, err := testenv.StartSNS(ctx)
		if err != nil {
			t.Fatalf("StartSNS returned error: %v", err)
		}
		t.Cleanup(func() { _ = env.Container.Terminate(context.Background()) })

		driver, err := snsevents.New(snsevents.Config{
			Region:   env.Region,
			Endpoint: env.Endpoint,
		})
		if err != nil {
			t.Fatalf("snsevents.New returned error: %v", err)
		}
		t.Cleanup(func() { _ = driver.Close() })

		return driver
	})
}
