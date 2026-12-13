package redisevents

import (
	"context"
	"errors"
	"time"

	"github.com/gomodule/redigo/redis"
	"goforj.dev/events/eventscore"
)

const (
	redisReadTimeout     = 3 * time.Second
	redisWriteTimeout    = 3 * time.Second
	redisMinRetryBackoff = 8 * time.Millisecond
	redisMaxRetryBackoff = 512 * time.Millisecond
	redisKeepAlive       = 5 * time.Minute
)

// Driver is a Redis pub/sub-backed events transport.
// @group Drivers
//
// Example: keep a Redis driver reference
//
//	var driver *redisevents.Driver
//	fmt.Println(driver == nil)
//	// true
type Driver struct {
	client        *redis.Pool
	lifetime      context.Context
	stop          context.CancelFunc
	owned         bool
	enableHeaders bool
}

// Config configures Redis transport construction.
// @group Config
//
// Example: define Redis driver config
//
//	cfg := redisevents.Config{Addr: "127.0.0.1:6379"}
//	_ = cfg
//
// Example: define Redis driver config with all fields
//
//	cfg := redisevents.Config{
//		Addr:   "127.0.0.1:6379",
//		Client: nil, // default: nil constructs a client from Addr
//		EnableHeaders: false, // opt in after subscribers support metadata envelopes
//	}
//	_ = cfg
type Config struct {
	Addr string
	// Client supplies a caller-owned pool. Subscriptions use its dialer for dedicated connections.
	Client *redis.Pool
	// EnableHeaders opts into versioned header framing and decoding, reserving the metadata prefix on these channels.
	// Enable it on subscribers before publishing headers. The default preserves every raw payload byte.
	EnableHeaders bool
}

// New constructs a Redis pub/sub-backed driver.
// @group Driver Constructors
//
// Example: construct a Redis driver
//
//	driver, _ := redisevents.New(redisevents.Config{Addr: "127.0.0.1:6379"})
//	_ = driver
func New(cfg Config) (*Driver, error) {
	owned := cfg.Client == nil
	if owned {
		if cfg.Addr == "" {
			return nil, errors.New("redisevents: Addr is required")
		}
		cfg.Client = newPool(cfg.Addr)
	} else if cfg.Client.DialContext == nil && cfg.Client.Dial == nil {
		return nil, errors.New("redisevents: client needs a dialer")
	}
	lifetime, stop := context.WithCancel(context.Background())
	return &Driver{client: cfg.Client, owned: owned, lifetime: lifetime, stop: stop, enableHeaders: cfg.EnableHeaders}, nil
}

// newPool bounds command latency while keeping idle subscribers connected.
func newPool(addr string) *redis.Pool {
	return &redis.Pool{
		MaxIdle: 8, MaxActive: 64, Wait: true, IdleTimeout: time.Minute,
		DialContext: func(ctx context.Context) (redis.Conn, error) {
			return redis.DialContext(ctx, "tcp", addr,
				redis.DialConnectTimeout(5*time.Second),
				redis.DialReadTimeout(redisReadTimeout),
				redis.DialWriteTimeout(redisWriteTimeout),
				redis.DialKeepAlive(redisKeepAlive),
			)
		},
	}
}

// command never replays a publish after an ambiguous response.
func (d *Driver) command(ctx context.Context, cmd string, args ...any) error {
	// Only the two empty contexts have no caller values, deadlines or cancellation to preserve.
	if ctx == context.Background() || ctx == context.TODO() {
		ctx = d.lifetime
	} else {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(d.lifetime, cancel)
		defer stop()
	}
	if err := d.lifetime.Err(); err != nil {
		return err
	}
	c, err := d.client.GetContext(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = redis.DoContext(c, ctx, cmd, args...)
	return err
}

// Driver reports the active backend kind.
// @group Drivers
//
// Example: inspect the driver kind
//
//	driver, _ := redisevents.New(redisevents.Config{Addr: "127.0.0.1:6379"})
//	_ = driver
func (d *Driver) Driver() eventscore.Driver {
	return eventscore.DriverRedis
}

// Ready checks Redis connectivity.
// @group Drivers
//
// Example: check Redis connectivity
//
//	driver, _ := redisevents.New(redisevents.Config{Addr: "127.0.0.1:6379"})
//	fmt.Println(driver.Ready(context.Background()) == nil)
//	// true
func (d *Driver) Ready(ctx context.Context) error {
	ctx = normalizeContext(ctx)
	return d.command(ctx, "PING")
}

// Publish publishes a topic payload via Redis pub/sub.
// @group Drivers
//
// Example: publish a raw message through Redis
//
//	driver, _ := redisevents.New(redisevents.Config{Addr: "127.0.0.1:6379"})
//	_ = driver.Publish(context.Background(), eventscore.Message{
//		Topic:   "users.created",
//		Payload: []byte(`{"id":"123"}`),
//	})
func (d *Driver) Publish(ctx context.Context, msg eventscore.Message) error {
	ctx = normalizeContext(ctx)
	payload, err := encodeMessage(msg, d.enableHeaders)
	if err != nil {
		return err
	}
	return d.command(ctx, "PUBLISH", msg.Topic, payload)
}

// Subscribe subscribes to a Redis pub/sub channel.
// @group Drivers
//
// Example: subscribe to a Redis channel
//
//	driver, _ := redisevents.New(redisevents.Config{Addr: "127.0.0.1:6379"})
//	sub, _ := driver.Subscribe(context.Background(), "users.created", func(ctx context.Context, msg eventscore.Message) error {
//		_ = ctx
//		_ = msg
//		return nil
//	})
//	fmt.Println(sub != nil)
//	// true
func (d *Driver) Subscribe(ctx context.Context, topic string, handler eventscore.MessageHandler) (eventscore.Subscription, error) {
	ctx = normalizeContext(ctx)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if handler == nil {
		return nil, errors.New("redisevents: handler is required")
	}
	if err := d.lifetime.Err(); err != nil {
		return nil, err
	}
	workerCtx, cancel := context.WithCancel(ctx)
	unlink := context.AfterFunc(d.lifetime, cancel)
	sub, err := d.listen(workerCtx, topic)
	if err != nil {
		unlink()
		cancel()
		return nil, err
	}
	go func() {
		defer unlink()
		defer cancel()
		delay := redisMinRetryBackoff
		for {
			d.consume(workerCtx, sub, handler)
			for {
				select {
				case <-workerCtx.Done():
					return
				case <-time.After(delay):
				}
				sub, err = d.listen(workerCtx, topic)
				if err == nil {
					delay = redisMinRetryBackoff
					break
				}
				delay = min(delay*2, redisMaxRetryBackoff)
			}
		}
	}()
	return &subscription{cancel: cancel}, nil
}

// listen waits for the subscription acknowledgement before the caller can publish.
func (d *Driver) listen(ctx context.Context, topic string) (*redis.PubSubConn, error) {
	var c redis.Conn
	var err error
	if d.client.DialContext != nil {
		c, err = d.client.DialContext(ctx)
	} else {
		c, err = d.client.Dial()
	}
	if err != nil {
		return nil, err
	}
	sub := &redis.PubSubConn{Conn: c}
	ack, cancel := context.WithTimeout(ctx, redisReadTimeout)
	defer cancel()
	if err = sub.Subscribe(topic); err == nil {
		switch reply := sub.ReceiveContext(ack).(type) {
		case redis.Subscription:
			return sub, nil
		case error:
			err = reply
		default:
			err = errors.New("redisevents: missing subscription acknowledgement")
		}
	}
	_ = c.Close()
	return nil, err
}

// consume overrides the command read timeout so quiet channels do not repeatedly reconnect.
func (d *Driver) consume(ctx context.Context, sub *redis.PubSubConn, handler eventscore.MessageHandler) {
	stop := context.AfterFunc(ctx, func() { _ = sub.Close() })
	defer func() {
		if stop() {
			_ = sub.Close()
		}
	}()
	for ctx.Err() == nil {
		switch msg := sub.ReceiveWithTimeout(0).(type) {
		case error:
			return
		case redis.Message:
			message, err := decodeMessage(msg.Data, d.enableHeaders)
			if err == nil && ctx.Err() == nil {
				message.Topic = msg.Channel
				_ = handler(ctx, message)
			}
		}
	}
}

// normalizeContext keeps direct driver calls consistent with the root bus facade.
func normalizeContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// Close closes the underlying Redis client.
// @group Lifecycle
//
// Example: close a Redis driver
//
//	driver, _ := redisevents.New(redisevents.Config{Addr: "127.0.0.1:6379"})
//	_ = driver.Close()
func (d *Driver) Close() error {
	d.stop()
	if d.owned {
		return d.client.Close()
	}
	return nil
}

type subscription struct{ cancel context.CancelFunc }

// Close allows handlers to stop their own subscription without waiting on themselves.
func (s *subscription) Close() error { s.cancel(); return nil }
