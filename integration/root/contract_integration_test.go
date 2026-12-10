package root

import (
	"testing"

	"goforj.dev/events"
	"goforj.dev/events/eventstest"
)

// TestSyncContractIntegration runs the shared delivery contract against the synchronous root bus.
func TestSyncContractIntegration(t *testing.T) {
	eventstest.RunBusContract(t, func(testing.TB) events.API {
		bus, err := events.NewSync()
		if err != nil {
			t.Fatalf("NewSync returned error: %v", err)
		}
		return bus
	})
}
