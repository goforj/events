// Package redis applies the shared integration contract to Redis pub/sub.
package redis

import (
	"context"
	"testing"

	"goforj.dev/events/driver/redisevents"
	"goforj.dev/events/eventscore"
	"goforj.dev/events/integration/scenario"
	"goforj.dev/events/integration/testenv"
)

// TestRedisDriverIntegration runs the shared driver contract against the Redis test server.
func TestRedisDriverIntegration(t *testing.T) {
	scenario.RunDriverContract(t, func(t testing.TB, ctx context.Context) eventscore.DriverAPI {
		t.Helper()

		env, err := testenv.StartRedis(ctx)
		if err != nil {
			t.Fatalf("StartRedis returned error: %v", err)
		}
		t.Cleanup(func() { _ = env.Container.Terminate(context.Background()) })

		driver, err := redisevents.New(redisevents.Config{Addr: env.Addr, EnableHeaders: true})
		if err != nil {
			t.Fatalf("redisevents.New returned error: %v", err)
		}
		t.Cleanup(func() { _ = driver.Close() })

		return driver
	})
}
