package events

import (
	"context"
	"testing"
)

// TestNewFakeRecordsPublishes verifies the root fake records published topic events.
func TestNewFakeRecordsPublishes(t *testing.T) {
	fake := NewFake()
	if err := fake.Bus().Publish(context.Background(), userCreated{}); err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}
	if got := fake.Count(); got != 1 {
		t.Fatalf("Count = %d, want 1", got)
	}
}

// TestNewFakeSupportsReadyAndContextPublish verifies readiness and context-aware publishing on the root fake.
func TestNewFakeSupportsReadyAndContextPublish(t *testing.T) {
	fake := NewFake()
	if err := fake.Bus().Ready(context.Background()); err != nil {
		t.Fatalf("Ready returned error: %v", err)
	}
	if err := fake.Bus().Publish(context.Background(), userCreated{}); err != nil {
		t.Fatalf("WithContext(...).Publish returned error: %v", err)
	}
	records := fake.Records()
	if len(records) != 1 {
		t.Fatalf("record count = %d, want 1", len(records))
	}
}
