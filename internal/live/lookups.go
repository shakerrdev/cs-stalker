package live

import (
	"errors"
	"sync"
	"time"

	"github.com/shakerrdev/cs-stalker/internal/api"
)

const (
	cacheTTL    = 30 * time.Minute
	failureTTL  = 2 * time.Minute
	maxAttempts = 3
)

type Fetcher struct {
	Name  string
	Fetch func(steam64id string) (any, error)
}

type Outcome struct {
	Value   any
	Err     error
	Pending bool
}

type lookupKey struct {
	source string
	id     string
}

type cached struct {
	value   any
	err     error
	fetched time.Time
	pending bool
}

type Lookups struct {
	fetchers []Fetcher
	jobs     chan lookupKey
	changed  func()
	now      func() time.Time
	backoff  time.Duration

	mu      sync.Mutex
	results map[lookupKey]*cached
}

func NewLookups(fetchers []Fetcher, workers int, changed func()) *Lookups {
	l := &Lookups{
		fetchers: fetchers,
		jobs:     make(chan lookupKey, 1024),
		changed:  changed,
		now:      time.Now,
		backoff:  time.Second,
		results:  make(map[lookupKey]*cached),
	}
	for range workers {
		go l.work()
	}
	return l
}

func (l *Lookups) Want(ids []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for _, id := range ids {
		for _, fetcher := range l.fetchers {
			key := lookupKey{fetcher.Name, id}
			if result, ok := l.results[key]; ok && (result.pending || !l.stale(result, now)) {
				continue
			}
			previous := l.results[key]
			next := &cached{pending: true}
			if previous != nil {
				next.value, next.err, next.fetched = previous.value, previous.err, previous.fetched
			}
			l.results[key] = next
			select {
			case l.jobs <- key:
			default:
				go func() { l.jobs <- key }()
			}
		}
	}
}

func (l *Lookups) stale(result *cached, now time.Time) bool {
	ttl := cacheTTL
	if result.err != nil {
		ttl = failureTTL
	}
	return now.Sub(result.fetched) >= ttl
}

func (l *Lookups) Get(id string) map[string]Outcome {
	l.mu.Lock()
	defer l.mu.Unlock()
	outcomes := make(map[string]Outcome, len(l.fetchers))
	for _, fetcher := range l.fetchers {
		result, ok := l.results[lookupKey{fetcher.Name, id}]
		if !ok {
			continue
		}
		outcomes[fetcher.Name] = Outcome{Value: result.value, Err: result.err, Pending: result.pending && result.value == nil && result.err == nil}
	}
	return outcomes
}

func (l *Lookups) work() {
	for key := range l.jobs {
		value, err := l.fetch(key)
		l.mu.Lock()
		l.results[key] = &cached{value: value, err: err, fetched: l.now()}
		l.mu.Unlock()
		if l.changed != nil {
			l.changed()
		}
	}
}

func (l *Lookups) fetch(key lookupKey) (any, error) {
	var fetch func(string) (any, error)
	for _, fetcher := range l.fetchers {
		if fetcher.Name == key.source {
			fetch = fetcher.Fetch
		}
	}

	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		var value any
		value, err = fetch(key.id)
		if err == nil {
			return value, nil
		}
		if errors.Is(err, api.ErrNotFound) || errors.Is(err, api.ErrHidden) {
			return nil, err
		}
		if attempt < maxAttempts {
			time.Sleep(l.backoff * time.Duration(attempt))
		}
	}
	return nil, err
}
