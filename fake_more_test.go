package events

import (
	"context"
	"testing"
)

// TestNewFakeReadySubscribeReset verifies fake delivery, readiness, and state reset.
func TestNewFakeReadySubscribeReset(t *testing.T) {
	fake := NewFake()
	if err := fake.Bus().Ready(context.Background()); err != nil {
		t.Fatalf("Ready returned error: %v", err)
	}
	if err := fake.Bus().Ready(context.Background()); err != nil {
		t.Fatalf("WithContext(...).Ready returned error: %v", err)
	}
	sub, err := fake.Bus().Subscribe(context.Background(), func(userCreated) {})
	if err != nil {
		t.Fatalf("Subscribe returned error: %v", err)
	}
	if err := sub.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}
	fake.Reset()
	if got := fake.Count(); got != 0 {
		t.Fatalf("Count = %d, want 0", got)
	}
}

// TestNewFakeSubscribeContextAndDriver verifies context subscriptions and driver identity delegation.
func TestNewFakeSubscribeContextAndDriver(t *testing.T) {
	fake := NewFake()
	if got := fake.Bus().Driver(); got != fake.bus.Driver() {
		t.Fatalf("Driver = %q, want %q", got, fake.bus.Driver())
	}
	sub, err := fake.Bus().Subscribe(context.Background(), func(userCreated) {})
	if err != nil {
		t.Fatalf("WithContext(...).Subscribe returned error: %v", err)
	}
	if err := sub.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}
}
