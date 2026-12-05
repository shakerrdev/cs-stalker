package live

import (
	"slices"
	"time"

	"github.com/shakerrdev/cs-stalker/internal/steamclient"
)

const (
	leaveGrace = 20 * time.Second
	clusterGap = 90 * time.Second
)

const (
	SourceGSI      = "gsi"
	SourceFallback = "fallback"
)

type Roster struct {
	floor    time.Time
	onMap    bool
	gsiSeen  bool
	previous map[uint64]bool
	current  []steamclient.Entry
	last     []steamclient.Entry
	source   string
}

func (r *Roster) GameStarted(at time.Time) {
	r.floor = at
	r.onMap = false
	r.gsiSeen = false
}

func (r *Roster) GameStopped(at time.Time) {
	if r.onMap {
		r.leave(at)
	}
	r.gsiSeen = false
}

func (r *Roster) GSI(onMap bool, at time.Time) {
	first := !r.gsiSeen
	r.gsiSeen = true
	switch {
	case onMap && !r.onMap:
		r.onMap = true
	case !onMap && r.onMap:
		r.leave(at)
	case !onMap && first && r.floor.IsZero():
		r.floor = at
	}
}

func (r *Roster) leave(at time.Time) {
	r.onMap = false
	r.floor = at.Add(leaveGrace)
	r.previous = make(map[uint64]bool, len(r.current))
	for _, entry := range r.current {
		r.previous[entry.SteamID] = true
	}
	if len(r.current) > 0 {
		r.last = r.current
	}
	r.current = nil
	r.source = ""
}

func (r *Roster) Update(entries []steamclient.Entry) {
	if r.gsiSeen && !r.onMap {
		r.current, r.source = nil, ""
		return
	}
	candidates := after(entries, r.floor)
	if r.gsiSeen && !r.floor.IsZero() {
		r.current, r.source = r.excludePrevious(candidates), SourceGSI
		return
	}
	r.current, r.source = newestCluster(candidates), SourceFallback
}

func (r *Roster) InMatch() bool {
	return r.onMap || !r.gsiSeen
}

func (r *Roster) Current() ([]steamclient.Entry, string) {
	return r.current, r.source
}

func (r *Roster) Last() []steamclient.Entry {
	return r.last
}

func (r *Roster) excludePrevious(candidates []steamclient.Entry) []steamclient.Entry {
	var firstNew time.Time
	for _, entry := range candidates {
		if !r.previous[entry.SteamID] && (firstNew.IsZero() || entry.At.Before(firstNew)) {
			firstNew = entry.At
		}
	}
	kept := candidates[:0:0]
	for _, entry := range candidates {
		if r.previous[entry.SteamID] && (firstNew.IsZero() || entry.At.Before(firstNew)) {
			continue
		}
		kept = append(kept, entry)
	}
	return kept
}

func after(entries []steamclient.Entry, floor time.Time) []steamclient.Entry {
	var kept []steamclient.Entry
	for _, entry := range entries {
		if entry.At.After(floor) {
			kept = append(kept, entry)
		}
	}
	slices.SortStableFunc(kept, func(a, b steamclient.Entry) int {
		return a.At.Compare(b.At)
	})
	return kept
}

func newestCluster(sorted []steamclient.Entry) []steamclient.Entry {
	if len(sorted) == 0 {
		return nil
	}
	start := len(sorted) - 1
	for start > 0 && sorted[start].At.Sub(sorted[start-1].At) <= clusterGap {
		start--
	}
	return slices.Clone(sorted[start:])
}

func ForGame(entries []steamclient.Entry, self uint64, app uint32) []steamclient.Entry {
	var kept []steamclient.Entry
	for _, entry := range entries {
		if entry.AppID == app && entry.SteamID != self {
			kept = append(kept, entry)
		}
	}
	return kept
}
