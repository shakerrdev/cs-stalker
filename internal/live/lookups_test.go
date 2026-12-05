package live

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shakerrdev/cs-stalker/internal/api"
)

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLookupsCachesAndRetries(t *testing.T) {
	var calls, flaky atomic.Int32
	var changes atomic.Int32
	l := NewLookups([]Fetcher{
		{Name: "steam", Fetch: func(id string) (any, error) {
			calls.Add(1)
			return "name-" + id, nil
		}},
		{Name: "faceit", Fetch: func(id string) (any, error) {
			if flaky.Add(1) < 3 {
				return nil, errors.New("503")
			}
			return 10, nil
		}},
	}, 8, func() { changes.Add(1) })
	l.backoff = time.Millisecond

	l.Want([]string{"1"})
	if got := l.Get("1"); !got["steam"].Pending && got["steam"].Value == nil {
		t.Fatalf("expected pending or done, got %+v", got)
	}
	waitFor(t, func() bool {
		got := l.Get("1")
		return got["steam"].Value == "name-1" && got["faceit"].Value == 10
	})
	if flaky.Load() != 3 {
		t.Fatalf("faceit attempts = %d, want 3", flaky.Load())
	}

	l.Want([]string{"1"})
	time.Sleep(20 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("steam calls = %d, want 1 (cached)", calls.Load())
	}
	if changes.Load() < 2 {
		t.Fatalf("changed called %d times", changes.Load())
	}
}

func TestLookupsNotFoundIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	l := NewLookups([]Fetcher{{Name: "leetify", Fetch: func(string) (any, error) {
		calls.Add(1)
		return nil, api.ErrNotFound
	}}}, 1, nil)
	l.backoff = time.Millisecond

	l.Want([]string{"2"})
	waitFor(t, func() bool { return l.Get("2")["leetify"].Err != nil })
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestLookupsRefetchesWhenStale(t *testing.T) {
	var calls atomic.Int32
	var mu sync.Mutex
	clock := time.Unix(0, 0)
	l := NewLookups([]Fetcher{{Name: "steam", Fetch: func(string) (any, error) {
		return calls.Add(1), nil
	}}}, 1, nil)
	l.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }

	l.Want([]string{"3"})
	waitFor(t, func() bool { return calls.Load() == 1 && !l.Get("3")["steam"].Pending })

	mu.Lock()
	clock = clock.Add(cacheTTL)
	mu.Unlock()
	l.Want([]string{"3"})
	if l.Get("3")["steam"].Value == nil {
		t.Fatal("stale value dropped while refreshing")
	}
	waitFor(t, func() bool { return calls.Load() == 2 })
}
