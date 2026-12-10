package root

import (
	"testing"

	"goforj.dev/events"
	"goforj.dev/events/eventstest"
)

// TestNullIntegrationPublishIsNoop verifies the root null bus never delivers published events.
func TestNullIntegrationPublishIsNoop(t *testing.T) {
	eventstest.RunNullBusContract(t, func(testing.TB) events.API {
		bus, err := events.NewNull()
		if err != nil {
			t.Fatalf("NewNull returned error: %v", err)
		}
		return bus
	})
}
