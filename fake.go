package events

import (
	"context"
	"sync"

	"goforj.dev/events/eventscore"
)

// Record captures one published event observed by a Fake bus.
// @group Testing
//
// Example: inspect a recorded event
//
//	type UserCreated struct {
//		ID string `json:"id"`
//	}
//
//	record := events.Record{Event: UserCreated{ID: "123"}}
//	fmt.Printf("%T\n", record.Event)
//	// main.UserCreated
type Record struct {
	Event any
}

// Fake provides a root-package testing helper that records published events.
// @group Testing
//
// Example: keep a fake for assertions in tests
//
//	fake := events.NewFake()
//	fmt.Println(fake.Count())
//	// 0
type Fake struct {
	bus *fakeBus
}

// NewFake creates a new fake event harness backed by the root sync bus.
// @group Testing
//
// Example: construct a recording fake
//
//	fake := events.NewFake()
//	fmt.Println(fake.Count())
//	// 0
func NewFake() *Fake {
	bus, err := NewSync()
	if err != nil {
		panic(err)
	}
	return &Fake{bus: &fakeBus{inner: bus}}
}

// Bus returns the wrapped API to inject into code under test.
// @group Testing
//
// Example: inject the fake bus into application code
//
//	fake := events.NewFake()
//	bus := fake.Bus()
//	fmt.Println(bus.Ready(context.Background()) == nil)
//	// true
func (f *Fake) Bus() API {
	return f.bus
}

// Records returns publish attempts in order, including failures.
// Each read copies exported event data, including pointers, slices and map values.
// Map keys, private fields and opaque handles retain their original identity.
// @group Testing
//
// Example: inspect a snapshot after reusing the input
//
//	type Invoice struct {
//		Items []string
//	}
//
//	fake := events.NewFake()
//	invoice := Invoice{Items: []string{"book"}}
//	if err := fake.Bus().Publish(context.Background(), invoice); err != nil {
//		panic(err)
//	}
//	invoice.Items[0] = "pen"
//	recorded := fake.Records()[0].Event.(Invoice)
//	fmt.Println(recorded.Items[0])
//	// book
func (f *Fake) Records() []Record {
	return f.bus.Records()
}

// Reset clears recorded publishes.
// @group Testing
//
// Example: clear recorded publishes
//
//	type UserCreated struct {
//		ID string `json:"id"`
//	}
//
//	fake := events.NewFake()
//	_ = fake.Bus().Publish(context.Background(), UserCreated{ID: "123"})
//	fake.Reset()
//	fmt.Println(fake.Count())
//	// 0
func (f *Fake) Reset() {
	f.bus.Reset()
}

// Count returns the total number of recorded publishes.
// @group Testing
//
// Example: count recorded publishes
//
//	type UserCreated struct {
//		ID string `json:"id"`
//	}
//
//	fake := events.NewFake()
//	_ = fake.Bus().Publish(context.Background(), UserCreated{ID: "123"})
//	fmt.Println(fake.Count())
//	// 1
func (f *Fake) Count() int {
	f.bus.mu.Lock()
	defer f.bus.mu.Unlock()
	return len(f.bus.records)
}

type fakeBus struct {
	inner API

	mu      sync.Mutex
	records []Record
}

// Driver preserves the wrapped backend identity for code exercised through the fake.
func (b *fakeBus) Driver() eventscore.Driver {
	return b.inner.Driver()
}

// Ready delegates readiness so the fake preserves the wrapped bus contract.
func (b *fakeBus) Ready(ctx context.Context) error {
	return b.inner.Ready(ctx)
}

// Publish records the attempt before delegation so failed publishes remain observable in tests.
func (b *fakeBus) Publish(ctx context.Context, event any) error {
	record := Record{Event: snapshotEvent(event)}
	b.mu.Lock()
	b.records = append(b.records, record)
	b.mu.Unlock()
	return b.inner.Publish(ctx, event)
}

// Subscribe delegates handler registration without introducing fake-only delivery semantics.
func (b *fakeBus) Subscribe(ctx context.Context, handler any) (Subscription, error) {
	return b.inner.Subscribe(ctx, handler)
}

// Records returns a snapshot so callers cannot mutate concurrent fake state.
func (b *fakeBus) Records() []Record {
	b.mu.Lock()
	records := b.records
	b.mu.Unlock()
	// Publish only appends and Reset drops the slice, so existing elements stay immutable.
	out := make([]Record, len(records))
	for i, record := range records {
		out[i].Event = snapshotEvent(record.Event)
	}
	return out
}

// Reset clears shared recording state without replacing the wrapped bus.
func (b *fakeBus) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.records = nil
}
