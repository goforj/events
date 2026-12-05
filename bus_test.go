package events

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/goforj/events/eventscore"
)

// TestNewDefaultsToSyncDriver verifies an unconfigured bus dispatches synchronously.
func TestNewDefaultsToSyncDriver(t *testing.T) {
	bus, err := New(Config{})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	if got := bus.Driver(); got != eventscore.DriverSync {
		t.Fatalf("Driver() = %q, want %q", got, eventscore.DriverSync)
	}
	if bus.codec == nil {
		t.Fatal("expected default codec")
	}
}

// TestBusConcurrentPublishAndSubscribe verifies a shared bus supports concurrent delivery and registration.
func TestBusConcurrentPublishAndSubscribe(t *testing.T) {
	bus, err := NewSync()
	if err != nil {
		t.Fatalf("NewSync returned error: %v", err)
	}

	var deliveries atomic.Int64
	permanent, err := bus.Subscribe(context.Background(), func(userCreated) {
		deliveries.Add(1)
	})
	if err != nil {
		t.Fatalf("Subscribe returned error: %v", err)
	}
	t.Cleanup(func() { _ = permanent.Close() })

	const publishers = 4
	const publishesPerWorker = 200
	var wg sync.WaitGroup
	for range publishers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range publishesPerWorker {
				if err := bus.Publish(context.Background(), userCreated{}); err != nil {
					t.Errorf("Publish returned error: %v", err)
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range publishesPerWorker {
			sub, subscribeErr := bus.Subscribe(context.Background(), func(userCreated) {})
			if subscribeErr != nil {
				t.Errorf("Subscribe returned error: %v", subscribeErr)
				return
			}
			if closeErr := sub.Close(); closeErr != nil {
				t.Errorf("Close returned error: %v", closeErr)
				return
			}
		}
	}()
	wg.Wait()

	if got, want := deliveries.Load(), int64(publishers*publishesPerWorker); got != want {
		t.Fatalf("deliveries = %d, want %d", got, want)
	}
}

// TestNewRejectsTransportOnlyDriverWithoutTransport prevents silent sync behavior under a misleading driver name.
func TestNewRejectsTransportOnlyDriverWithoutTransport(t *testing.T) {
	_, err := New(Config{Driver: eventscore.DriverNATS})
	if !errors.Is(err, ErrUnsupportedDriver) {
		t.Fatalf("New error = %v, want %v", err, ErrUnsupportedDriver)
	}
}

// TestNewRejectsTypedNilCollaborators verifies interface wrapping cannot defer wiring failures to first use.
func TestNewRejectsTypedNilCollaborators(t *testing.T) {
	var transport *fakeTransport
	if _, err := New(Config{Transport: transport}); !errors.Is(err, ErrNilTransport) {
		t.Fatalf("New typed-nil transport error = %v, want %v", err, ErrNilTransport)
	}

	var codec *codecFailure
	if _, err := New(Config{Codec: codec}); !errors.Is(err, ErrNilCodec) {
		t.Fatalf("New typed-nil codec error = %v, want %v", err, ErrNilCodec)
	}
	if _, err := NewSync(WithCodec(codec)); !errors.Is(err, ErrNilCodec) {
		t.Fatalf("NewSync typed-nil codec option error = %v, want %v", err, ErrNilCodec)
	}
}

// TestNewSync verifies the explicit synchronous constructor returns a usable bus.
func TestNewSync(t *testing.T) {
	bus, err := NewSync()
	if err != nil {
		t.Fatalf("NewSync returned error: %v", err)
	}
	if got := bus.Driver(); got != eventscore.DriverSync {
		t.Fatalf("Driver() = %q, want %q", got, eventscore.DriverSync)
	}
}

// TestNewNull verifies the null constructor accepts publishes without delivery.
func TestNewNull(t *testing.T) {
	bus, err := NewNull()
	if err != nil {
		t.Fatalf("NewNull returned error: %v", err)
	}
	if got := bus.Driver(); got != eventscore.DriverNull {
		t.Fatalf("Driver() = %q, want %q", got, eventscore.DriverNull)
	}
}

// TestReadyUsesBackgroundContext verifies the convenience readiness probe supplies a non-nil context.
func TestReadyUsesBackgroundContext(t *testing.T) {
	bus, err := NewSync()
	if err != nil {
		t.Fatalf("NewSync returned error: %v", err)
	}
	if err := bus.Ready(context.Background()); err != nil {
		t.Fatalf("Ready returned error: %v", err)
	}
	if err := bus.Ready(nil); err != nil {
		t.Fatalf("Ready(nil) returned error: %v", err)
	}
}
