package redisevents

import (
	"context"
	"os"
	"testing"

	"goforj.dev/events/eventscore"
)

// BenchmarkRedisPublish compares empty and cancellable callers on a dedicated Redis server.
func BenchmarkRedisPublish(b *testing.B) {
	addr := os.Getenv("REDIS_BENCH_ADDR")
	if addr == "" {
		b.Skip("set REDIS_BENCH_ADDR to a disposable Redis server")
	}
	d, err := New(Config{Addr: addr})
	if err != nil {
		b.Fatal(err)
	}
	defer d.Close()
	msg := eventscore.Message{Topic: "goforj.benchmark", Payload: make([]byte, 256)}
	for _, name := range []string{"background", "cancellable"} {
		b.Run(name, func(b *testing.B) {
			ctx := context.Background()
			if name == "cancellable" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				defer cancel()
			}
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if err := d.Publish(ctx, msg); err != nil {
						b.Error(err)
						return
					}
				}
			})
		})
	}
}
