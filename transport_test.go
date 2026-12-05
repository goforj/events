package events

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/goforj/events/eventscore"
)

type fakeTransport struct {
	mu           sync.Mutex
	published    []eventscore.Message
	subscribers  map[string]eventscore.MessageHandler
	readyCtx     context.Context
	readyErr     error
	publishErr   error
	subscribeErr error
	lastCtx      context.Context
}

// newFakeTransport initializes the in-memory subscription table used by transport delegation tests.
func newFakeTransport() *fakeTransport {
	return &fakeTransport{subscribers: make(map[string]eventscore.MessageHandler)}
}

// Driver reports a stable concrete driver so bus construction can exercise transport configuration.
func (f *fakeTransport) Driver() eventscore.Driver { return eventscore.DriverNATS }

// Ready returns the configured readiness failure without contacting an external broker.
func (f *fakeTransport) Ready(ctx context.Context) error {
	f.readyCtx = ctx
	return f.readyErr
}

// PublishContext records the message and synchronously invokes the topic subscriber.
func (f *fakeTransport) PublishContext(ctx context.Context, msg eventscore.Message) error {
	f.lastCtx = ctx
	if f.publishErr != nil {
		return f.publishErr
	}
	f.mu.Lock()
	f.published = append(f.published, msg)
	handler := f.subscribers[msg.Topic]
	f.mu.Unlock()
	if handler != nil {
		return handler(context.Background(), msg)
	}
	return nil
}

// SubscribeContext installs one topic handler and returns a subscription that removes it.
func (f *fakeTransport) SubscribeContext(_ context.Context, topic string, handler eventscore.MessageHandler) (eventscore.Subscription, error) {
	if f.subscribeErr != nil {
		return nil, f.subscribeErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.subscribers[topic] = handler
	return fakeTransportSubscription(func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.subscribers, topic)
	}), nil
}

type fakeTransportSubscription func()

// Close invokes the captured removal function exactly as a transport subscription would.
func (f fakeTransportSubscription) Close() error {
	f()
	return nil
}

// TestBusWithTransportDelegatesReady verifies readiness reaches the configured transport driver.
func TestBusWithTransportDelegatesReady(t *testing.T) {
	want := errors.New("not ready")
	transport := newFakeTransport()
	transport.readyErr = want
	bus, err := New(Config{Transport: transport})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	ctx := t.Context()
	if err := bus.Ready(ctx); !errors.Is(err, want) {
		t.Fatalf("Ready error = %v, want %v", err, want)
	}
	if transport.readyCtx != ctx {
		t.Fatalf("transport received %v, want caller context", transport.readyCtx)
	}
	if err := bus.Ready(nil); !errors.Is(err, want) {
		t.Fatalf("Ready(nil) error = %v, want %v", err, want)
	}
	if transport.readyCtx != context.Background() {
		t.Fatalf("transport received %v, want background context", transport.readyCtx)
	}
}

// TestBusWithTransportPublishesAndReceives verifies transport payloads round-trip through registered handlers.
func TestBusWithTransportPublishesAndReceives(t *testing.T) {
	transport := newFakeTransport()
	bus, err := New(Config{Transport: transport})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	called := false
	_, err = bus.Subscribe(context.Background(), func(userCreated) { called = true })
	if err != nil {
		t.Fatalf("Subscribe returned error: %v", err)
	}
	if err := bus.Publish(context.Background(), userCreated{}); err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}
	if !called {
		t.Fatal("expected transport-backed delivery")
	}
	if len(transport.published) != 1 {
		t.Fatalf("published count = %d, want 1", len(transport.published))
	}
	if transport.published[0].Topic != "user.created" {
		t.Fatalf("published topic = %q, want %q", transport.published[0].Topic, "user.created")
	}
}

// TestTransportSubscriptionClosesWhenLastHandlerRemoved verifies shared transport subscriptions outlive individual handlers only as needed.
func TestTransportSubscriptionClosesWhenLastHandlerRemoved(t *testing.T) {
	transport := newFakeTransport()
	bus, err := New(Config{Transport: transport})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	sub, err := bus.Subscribe(context.Background(), func(userCreated) {})
	if err != nil {
		t.Fatalf("Subscribe returned error: %v", err)
	}
	if err := sub.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}
	transport.mu.Lock()
	_, ok := transport.subscribers["user.created"]
	transport.mu.Unlock()
	if ok {
		t.Fatal("expected transport subscriber removal")
	}
}

// TestBusWithTransportPropagatesPublishError verifies driver publish failures remain observable.
func TestBusWithTransportPropagatesPublishError(t *testing.T) {
	want := errors.New("publish failed")
	transport := newFakeTransport()
	transport.publishErr = want

	bus, err := New(Config{Transport: transport})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	if err := bus.Publish(context.Background(), userCreated{}); !errors.Is(err, want) {
		t.Fatalf("Publish error = %v, want %v", err, want)
	}
}

// TestBusWithTransportUsesBackgroundContextForNilPublishContext verifies nil publish contexts are normalized before driver calls.
func TestBusWithTransportUsesBackgroundContextForNilPublishContext(t *testing.T) {
	transport := newFakeTransport()
	bus, err := New(Config{Transport: transport})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	if err := bus.Publish(nil, userCreated{}); err != nil {
		t.Fatalf("Publish(nil) returned error: %v", err)
	}
	if transport.lastCtx == nil {
		t.Fatal("expected non-nil context to be forwarded")
	}
}

// TestBusWithTransportRollsBackHandlerOnSubscribeError verifies failed transport setup leaves no registered handler behind.
func TestBusWithTransportRollsBackHandlerOnSubscribeError(t *testing.T) {
	want := errors.New("subscribe failed")
	transport := newFakeTransport()
	transport.subscribeErr = want

	bus, err := New(Config{Transport: transport})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	if _, err := bus.Subscribe(context.Background(), func(userCreated) {}); !errors.Is(err, want) {
		t.Fatalf("Subscribe error = %v, want %v", err, want)
	}

	bus.mu.RLock()
	defer bus.mu.RUnlock()
	if len(bus.handlers["user.created"]) != 0 {
		t.Fatal("expected failed subscribe to roll back registered handler")
	}
}
