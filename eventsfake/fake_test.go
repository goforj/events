package eventsfake

import (
	"context"
	"testing"
)

type fakeEvent struct{}

// TestFakeRecordsPublishes verifies the reusable fake captures published events.
func TestFakeRecordsPublishes(t *testing.T) {
	fake := New()
	if err := fake.Bus().Publish(context.Background(), fakeEvent{}); err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}
	fake.AssertCount(t, 1)
}

// TestFakeReset verifies recorded events are cleared without replacing the bus.
func TestFakeReset(t *testing.T) {
	fake := New()
	if err := fake.Bus().Publish(context.Background(), fakeEvent{}); err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}
	fake.Reset()
	fake.AssertNothingPublished(t)
}

// TestRecordedData verifies that assertion helpers observe the same independent history as the root fake.
func TestRecordedData(t *testing.T) {
	type Invoice struct{ Items []string }
	fake := New()
	invoice := Invoice{Items: []string{"book"}}
	if err := fake.Bus().Publish(t.Context(), invoice); err != nil {
		t.Fatal(err)
	}
	invoice.Items[0] = "pen"
	fake.AssertCount(t, 1)
	got := fake.Records()[0].Event.(Invoice)
	if got.Items[0] != "book" {
		t.Fatal("publisher changed a record")
	}
	got.Items[0] = "eraser"
	if fake.Records()[0].Event.(Invoice).Items[0] != "book" {
		t.Fatal("reader changed a record")
	}
}
