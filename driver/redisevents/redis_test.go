package redisevents

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gomodule/redigo/redis"
	"goforj.dev/events/eventscore"
)

// TestNewRequiresAddrOrClient verifies Redis construction requires an address or injected client.
func TestNewRequiresAddrOrClient(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("expected error")
	}
}

// TestDriverConstant verifies the Redis registry identifier remains stable.
func TestDriverConstant(t *testing.T) {
	driver := &Driver{}
	if got := driver.Driver(); got != eventscore.DriverRedis {
		t.Fatalf("Driver() = %q, want %q", got, eventscore.DriverRedis)
	}
}

// TestNewWithAddr verifies address-based construction creates an owned Redis client.
func TestNewWithAddr(t *testing.T) {
	driver, err := New(Config{Addr: "127.0.0.1:6379"})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	if driver.client == nil {
		t.Fatal("expected client")
	}
	_ = driver.Close()
}

// TestInvalidPool rejects a connection source that cannot subscribe.
func TestInvalidPool(t *testing.T) {
	if _, err := New(Config{Client: &redis.Pool{}}); err == nil {
		t.Fatal("expected missing dialer error")
	}
}

// TestReconnect verifies that subscriptions recover without replaying missed messages.
func TestReconnect(t *testing.T) {
	srv := startMiniRedis(t)
	d, err := New(Config{Addr: srv.Addr()})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	got := make(chan struct{}, 1)
	sub, err := d.Subscribe(t.Context(), "orders", func(context.Context, eventscore.Message) error {
		select {
		case got <- struct{}{}:
		default:
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	srv.Close()
	if err := srv.Restart(); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
		srv.Publish("orders", "ok")
		select {
		case <-got:
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Fatal("subscription did not recover")
}

// TestNewWithClient verifies injected Redis clients bypass address validation.
func TestNewWithClient(t *testing.T) {
	srv := startMiniRedis(t)

	client := newPool(srv.Addr())
	t.Cleanup(func() { _ = client.Close() })

	driver, err := New(Config{Client: client})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	if driver.client != client {
		t.Fatal("expected New to reuse provided client")
	}
}

// TestReady verifies Redis readiness delegates to Ping with caller context.
func TestReady(t *testing.T) {
	srv := startMiniRedis(t)

	driver, err := New(Config{Addr: srv.Addr()})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	t.Cleanup(func() { _ = driver.Close() })

	if err := driver.Ready(context.Background()); err != nil {
		t.Fatalf("Ready returned error: %v", err)
	}
}

// TestPublishAndSubscribeContext verifies Redis payloads round-trip through Pub/Sub.
func TestPublishAndSubscribeContext(t *testing.T) {
	srv := startMiniRedis(t)

	driver, err := New(Config{Addr: srv.Addr()})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	t.Cleanup(func() { _ = driver.Close() })

	received := make(chan eventscore.Message, 1)
	sub, err := driver.Subscribe(context.Background(), "orders.created", func(_ context.Context, msg eventscore.Message) error {
		received <- msg
		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe returned error: %v", err)
	}
	t.Cleanup(func() { _ = sub.Close() })

	if err := driver.Publish(context.Background(), eventscore.Message{
		Topic:   "orders.created",
		Payload: []byte(`{"id":"123"}`),
	}); err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}

	select {
	case msg := <-received:
		if msg.Topic != "orders.created" {
			t.Fatalf("Topic = %q, want %q", msg.Topic, "orders.created")
		}
		if string(msg.Payload) != `{"id":"123"}` {
			t.Fatalf("Payload = %q", string(msg.Payload))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for subscribed message")
	}
}

// TestSubscribeContextHonorsCanceledContext verifies canceled subscriptions do not start delivery.
func TestSubscribeContextHonorsCanceledContext(t *testing.T) {
	srv := startMiniRedis(t)

	driver, err := New(Config{Addr: srv.Addr()})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	t.Cleanup(func() { _ = driver.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := driver.Subscribe(ctx, "orders.created", func(context.Context, eventscore.Message) error {
		return nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Subscribe() error = %v, want wrapping %v", err, context.Canceled)
	}
}

// TestSubscriptionCloseStopsDelivery verifies closing Redis subscriptions terminates future callbacks.
func TestSubscriptionCloseStopsDelivery(t *testing.T) {
	srv := startMiniRedis(t)

	driver, err := New(Config{Addr: srv.Addr()})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	t.Cleanup(func() { _ = driver.Close() })

	received := make(chan struct{}, 1)
	sub, err := driver.Subscribe(context.Background(), "orders.created", func(_ context.Context, msg eventscore.Message) error {
		received <- struct{}{}
		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe returned error: %v", err)
	}

	if err := sub.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}

	if err := driver.Publish(context.Background(), eventscore.Message{
		Topic:   "orders.created",
		Payload: []byte(`{"id":"123"}`),
	}); err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}

	select {
	case <-received:
		t.Fatal("received message after closing subscription")
	case <-time.After(300 * time.Millisecond):
	}
}

// startMiniRedis starts an isolated in-process server and registers deterministic shutdown.
func startMiniRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()

	srv, err := miniredis.Run()
	if err != nil {
		t.Skipf("embedded Redis server unavailable in current environment: %v", err)
	}
	t.Cleanup(srv.Close)
	return srv
}

// TestCloseLeavesInjectedPoolUsable ensures driver shutdown does not close a shared application pool.
func TestCloseLeavesInjectedPoolUsable(t *testing.T) {
	srv := startMiniRedis(t)
	pool := newPool(srv.Addr())
	defer pool.Close()
	d, err := New(Config{Client: pool})
	if err != nil {
		t.Fatal(err)
	}
	sub, err := d.Subscribe(t.Context(), "orders", func(context.Context, eventscore.Message) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.Ready(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatalf("closed driver: %v", err)
	}
	if _, err := d.Subscribe(t.Context(), "other", func(context.Context, eventscore.Message) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("closed subscribe: %v", err)
	}
	c := pool.Get()
	defer c.Close()
	if _, err := c.Do("PING"); err != nil {
		t.Fatal(err)
	}
}

// TestSubscribeFailures verifies connection and acknowledgement errors reach the caller.
func TestSubscribeFailures(t *testing.T) {
	failed := errors.New("dial unavailable")
	pool := &redis.Pool{Dial: func() (redis.Conn, error) { return nil, failed }}
	defer pool.Close()
	d, err := New(Config{Client: pool})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	h := func(context.Context, eventscore.Message) error { return nil }
	if _, err := d.Subscribe(nil, "orders", nil); err == nil {
		t.Fatal("accepted missing handler")
	}
	if err := d.Ready(nil); !errors.Is(err, failed) {
		t.Fatalf("Ready: %v", err)
	}
	if _, err := d.Subscribe(t.Context(), "orders", h); !errors.Is(err, failed) {
		t.Fatalf("Subscribe: %v", err)
	}
	srv := startMiniRedis(t)
	srv.RequireAuth("required")
	protected, err := New(Config{Addr: srv.Addr()})
	if err != nil {
		t.Fatal(err)
	}
	defer protected.Close()
	if _, err := protected.Subscribe(t.Context(), "orders", h); err == nil {
		t.Fatal("subscription returned without acknowledgement")
	}
}

// TestCancelDuringReconnect verifies driver shutdown terminates the backoff loop.
func TestCancelDuringReconnect(t *testing.T) {
	srv := startMiniRedis(t)
	pool := newPool(srv.Addr())
	defer pool.Close()
	dial := pool.DialContext
	attempts := 0
	reconnecting := make(chan struct{})
	stopped := make(chan struct{})
	pool.DialContext = func(ctx context.Context) (redis.Conn, error) {
		attempts++
		if attempts == 3 {
			close(reconnecting)
			<-ctx.Done()
			close(stopped)
			return nil, ctx.Err()
		}
		return dial(ctx)
	}
	driver, err := New(Config{Client: pool})
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	sub, err := driver.Subscribe(t.Context(), "orders", func(context.Context, eventscore.Message) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	srv.Close()
	select {
	case <-reconnecting:
	case <-time.After(3 * time.Second):
		t.Fatal("missing reconnect")
	}
	if err := driver.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("dial did not stop on shutdown")
	}
}

// TestCloseCancelsPublisher prevents a blocked publish from resuming after shutdown.
func TestCloseCancelsPublisher(t *testing.T) {
	pool := &redis.Pool{}
	defer pool.Close()
	started := make(chan struct{})
	pool.DialContext = func(ctx context.Context) (redis.Conn, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	d, err := New(Config{Client: pool})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- d.Publish(ctx, eventscore.Message{Topic: "orders"}) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("publisher did not start dialing")
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("publish after close: %v", err)
	}
}

// TestEmptyPublishContextsUseLifetime checks that Close can still interrupt a blocked pool dial.
func TestEmptyPublishContextsUseLifetime(t *testing.T) {
	for _, ctx := range []context.Context{context.Background(), context.TODO(), nil} {
		started := make(chan context.Context, 1)
		pool := &redis.Pool{DialContext: func(dial context.Context) (redis.Conn, error) {
			started <- dial
			<-dial.Done()
			return nil, dial.Err()
		}}
		t.Cleanup(func() { _ = pool.Close() })
		d, err := New(Config{Client: pool})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Close() })
		done := make(chan error, 1)
		go func() { done <- d.Publish(ctx, eventscore.Message{Topic: "orders"}) }()
		select {
		case dial := <-started:
			if dial != d.lifetime {
				t.Fatal("empty caller context created a per-command lifetime")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("dial never started")
		}
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("publish returned %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("Close did not cancel the dial")
		}
	}
}

// TestPublishContextValues protects custom pool dialers even when the caller has no deadline.
func TestPublishContextValues(t *testing.T) {
	type key struct{}
	sentinel := errors.New("dial stopped")
	pool := &redis.Pool{DialContext: func(ctx context.Context) (redis.Conn, error) {
		if ctx.Value(key{}) != "caller" {
			t.Fatal("lost context value")
		}
		return nil, sentinel
	}}
	defer pool.Close()
	d, err := New(Config{Client: pool})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.Ready(context.WithValue(context.Background(), key{}, "caller")); !errors.Is(err, sentinel) {
		t.Fatalf("Ready returned %v", err)
	}
}
