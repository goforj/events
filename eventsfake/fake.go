package eventsfake

import (
	"testing"

	"goforj.dev/events"
)

// Record captures one published event observed by the fake.
type Record struct {
	Event any
}

// Fake provides an assertion-oriented event bus test harness.
type Fake struct {
	recorder *events.Fake
}

// New creates a new fake event harness.
func New() *Fake {
	return &Fake{recorder: events.NewFake()}
}

// Bus returns the wrapped API to inject into code under test.
func (f *Fake) Bus() events.API {
	return f.recorder.Bus()
}

// Records returns the root fake's snapshots in the original eventsfake.Record type.
func (f *Fake) Records() []Record {
	records := f.recorder.Records()
	out := make([]Record, len(records))
	for i, record := range records {
		out[i] = Record(record)
	}
	return out
}

// Reset clears recorded publishes.
func (f *Fake) Reset() {
	f.recorder.Reset()
}

// Count returns the total number of recorded publishes.
func (f *Fake) Count() int {
	return f.recorder.Count()
}

// AssertCount verifies the number of recorded publishes.
func (f *Fake) AssertCount(t testing.TB, want int) {
	t.Helper()
	if got := f.Count(); got != want {
		t.Fatalf("publish count = %d, want %d", got, want)
	}
}

// AssertNothingPublished verifies that no publishes were recorded.
func (f *Fake) AssertNothingPublished(t testing.TB) {
	t.Helper()
	f.AssertCount(t, 0)
}
