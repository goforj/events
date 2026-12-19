package events

import (
	"errors"
	"sync"
	"testing"
)

// TestFakeHistory isolates producer and reader mutations across nested event data.
func TestFakeHistory(t *testing.T) {
	type Item struct{ Labels map[string][]byte }
	type Invoice struct {
		Lines    [1]any
		Internal []int `json:"-"`
	}
	fake := NewFake()
	input := &Invoice{
		Lines:    [1]any{&Item{Labels: map[string][]byte{"state": []byte("new")}}},
		Internal: []int{1},
	}
	if err := fake.Bus().Publish(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	input.Lines[0].(*Item).Labels["state"][0] = 'X'
	input.Internal[0] = 2
	for range 2 {
		got := fake.Records()[0].Event.(*Invoice)
		labels := got.Lines[0].(*Item).Labels
		if string(labels["state"]) != "new" || got.Internal[0] != 1 {
			t.Fatal("record changed after publication")
		}
		labels["state"][0] = 'Y'
		delete(labels, "state")
		got.Internal[0] = 3
	}
}

// TestFakeRejectedHistory preserves invalid attempts, including cyclic payloads.
func TestFakeRejectedHistory(t *testing.T) {
	type Node struct {
		Next   *Node
		Values map[string]any
		Items  []any
	}
	fake := NewFake()
	if err := fake.Bus().Publish(t.Context(), nil); !errors.Is(err, ErrNilEvent) {
		t.Fatal(err)
	}
	var missing *Node
	if err := fake.Bus().Publish(t.Context(), missing); !errors.Is(err, ErrNilEvent) {
		t.Fatal(err)
	}
	n := &Node{Values: map[string]any{}, Items: make([]any, 1)}
	n.Next = n
	n.Values["self"] = n.Values
	n.Items[0] = n.Items
	if err := fake.Bus().Publish(t.Context(), n); err == nil {
		t.Fatal("accepted cyclic payload")
	}
	records := fake.Records()
	if len(records) != 3 || records[0].Event != nil || records[1].Event != missing {
		t.Fatal("lost failed attempt")
	}
	got := records[2].Event.(*Node)
	if got == n || got.Next != got {
		t.Fatal("pointer cycle changed")
	}
	got.Values["self"].(map[string]any)["new"] = true
	got.Items[0].([]any)[0] = nil
	if got.Values["new"] != true || got.Items[0] != nil || n.Items[0] == nil || len(n.Values) != 1 {
		t.Fatal("shared or lost cycle")
	}
}

// TestFakeConcurrentReaders checks that readers can edit their own snapshots during a reset.
func TestFakeConcurrentReaders(t *testing.T) {
	type Receipt struct{ Data []byte }
	fake := NewFake()
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fake.Bus().Publish(t.Context(), Receipt{[]byte("a")}); err != nil {
				t.Error(err)
			}
			for _, r := range fake.Records() {
				r.Event.(Receipt).Data[0] = 'b'
			}
		}()
	}
	fake.Reset()
	wg.Wait()
	for _, r := range fake.Records() {
		if string(r.Event.(Receipt).Data) != "a" {
			t.Fatal("reader modified history")
		}
	}
}

// TestFakeValueTypes preserves nil interfaces, private state and concrete pointer types.
func TestFakeValueTypes(t *testing.T) {
	type ID *int
	type Event struct {
		ID      ID
		Body    any
		Tags    []string
		Meta    map[string]string
		private string
	}
	n := 7
	fake := NewFake()
	if err := fake.Bus().Publish(t.Context(), Event{ID: &n, private: "kept"}); err != nil {
		t.Fatal(err)
	}
	n = 8
	got := fake.Records()[0].Event.(Event)
	if *got.ID != 7 || got.Body != nil || got.Tags != nil || got.Meta != nil || got.private != "kept" {
		t.Fatal("event shape changed")
	}
}
