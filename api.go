package events

import (
	"context"

	"github.com/goforj/events/eventscore"
)

// API is the root application-facing bus contract.
// @group Core
//
// Example: keep an API-typed bus reference
//
//	api, _ := events.NewSync()
//	var bus events.API = api
//	fmt.Println(bus.Driver())
//	// sync
type API interface {
	// Driver reports the active bus backend.
	// @group Core
	//
	// Example: inspect the active backend through the interface
	//
	//	api, _ := events.NewSync()
	//	var bus events.API = api
	//	fmt.Println(bus.Driver())
	//	// sync
	Driver() eventscore.Driver
	// Ready performs a readiness check with the supplied context.
	// @group Core
	//
	// Example: check readiness through the interface
	//
	//	api, _ := events.NewSync()
	//	var bus events.API = api
	//	fmt.Println(bus.Ready(context.Background()) == nil)
	//	// true
	Ready(ctx context.Context) error
	// Publish dispatches an event with the supplied context.
	// @group Core
	//
	// Example: publish a typed event through the interface
	//
	//	type UserCreated struct {
	//		ID string `json:"id"`
	//	}
	//
	//	api, _ := events.NewSync()
	//	var bus events.API = api
	//	_, _ = bus.Subscribe(context.Background(), func(event UserCreated) {
	//		fmt.Println(event.ID)
	//	})
	//	_ = bus.Publish(context.Background(), UserCreated{ID: "123"})
	//	// 123
	Publish(ctx context.Context, event any) error
	// Subscribe registers a typed handler with the supplied context.
	// @group Core
	//
	// Example: subscribe through the interface
	//
	//	type UserCreated struct {
	//		ID string `json:"id"`
	//	}
	//
	//	api, _ := events.NewSync()
	//	var bus events.API = api
	//	sub, _ := bus.Subscribe(context.Background(), func(ctx context.Context, event UserCreated) error {
	//		_ = ctx
	//		_ = event
	//		return nil
	//	})
	//	defer sub.Close()
	Subscribe(ctx context.Context, handler any) (Subscription, error)
}

// Subscription releases a subscription when closed.
// @group Subscribe
//
// Example: unsubscribe from a typed event
//
//	type UserCreated struct {
//		ID string `json:"id"`
//	}
//
//	bus, _ := events.NewSync()
//	sub, _ := bus.Subscribe(context.Background(), func(event UserCreated) {
//		fmt.Println("received", event.ID)
//	})
//	_ = bus.Publish(context.Background(), UserCreated{ID: "123"})
//	_ = sub.Close()
//	_ = bus.Publish(context.Background(), UserCreated{ID: "456"})
//	// received 123
type Subscription = eventscore.Subscription
