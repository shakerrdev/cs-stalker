package live

import (
	"slices"
	"testing"
	"time"

	"github.com/shakerrdev/cs-stalker/internal/steamclient"
)

var t0 = time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)

func at(seconds int) time.Time {
	return t0.Add(time.Duration(seconds) * time.Second)
}

func entry(id uint64, seconds int) steamclient.Entry {
	return steamclient.Entry{SteamID: id, AppID: steamclient.CS2AppID, At: at(seconds)}
}

func ids(entries []steamclient.Entry) []uint64 {
	out := make([]uint64, len(entries))
	for i, e := range entries {
		out[i] = e.SteamID
	}
	return out
}

func assertRoster(t *testing.T, r *Roster, entries []steamclient.Entry, want []uint64, source string) {
	t.Helper()
	r.Update(entries)
	got, gotSource := r.Current()
	if !slices.Equal(ids(got), want) || gotSource != source {
		t.Fatalf("roster = %v (%q), want %v (%q)", ids(got), gotSource, want, source)
	}
}

func TestRosterAfterGameStart(t *testing.T) {
	var r Roster
	r.GameStarted(at(0))
	r.GSI(false, at(30))

	old := []steamclient.Entry{entry(1, -600), entry(2, -590)}
	assertRoster(t, &r, old, nil, "")

	r.GSI(true, at(100))
	entries := append(old, entry(3, 110), entry(4, 112), entry(5, 115))
	assertRoster(t, &r, entries, []uint64{3, 4, 5}, SourceGSI)
}

func TestRosterBetweenMatches(t *testing.T) {
	var r Roster
	r.GameStarted(at(0))
	r.GSI(true, at(10))
	first := []steamclient.Entry{entry(1, 20), entry(2, 21), entry(3, 22)}
	assertRoster(t, &r, first, []uint64{1, 2, 3}, SourceGSI)

	restamped := []steamclient.Entry{entry(1, 2000), entry(2, 2000), entry(3, 2001)}
	r.Update(restamped)
	r.GSI(false, at(2000))
	if got := ids(r.Last()); !slices.Equal(got, []uint64{1, 2, 3}) {
		t.Fatalf("last = %v", got)
	}
	assertRoster(t, &r, restamped, nil, "")

	r.GSI(true, at(2100))
	second := append(restamped, entry(4, 2110), entry(5, 2111))
	assertRoster(t, &r, second, []uint64{4, 5}, SourceGSI)
}

func TestRosterExcludesLateRestampFromPreviousMatch(t *testing.T) {
	var r Roster
	r.GameStarted(at(0))
	r.GSI(true, at(10))
	assertRoster(t, &r, []steamclient.Entry{entry(1, 20), entry(2, 21)}, []uint64{1, 2}, SourceGSI)
	r.GSI(false, at(1000))

	r.GSI(true, at(1100))
	entries := []steamclient.Entry{entry(1, 1030), entry(2, 1000), entry(7, 1110), entry(8, 1111)}
	assertRoster(t, &r, entries, []uint64{7, 8}, SourceGSI)
}

func TestRosterKeepsPreviousPlayerSeenAgain(t *testing.T) {
	var r Roster
	r.GameStarted(at(0))
	r.GSI(true, at(10))
	assertRoster(t, &r, []steamclient.Entry{entry(1, 20), entry(2, 21)}, []uint64{1, 2}, SourceGSI)
	r.GSI(false, at(1000))

	r.GSI(true, at(1100))
	entries := []steamclient.Entry{entry(2, 1000), entry(7, 1110), entry(1, 1112), entry(8, 1111)}
	assertRoster(t, &r, entries, []uint64{7, 8, 1}, SourceGSI)
}

func TestRosterFallbackWhenStartedMidMatch(t *testing.T) {
	var r Roster
	entries := []steamclient.Entry{entry(1, 0), entry(2, 5), entry(3, 500), entry(4, 560), entry(5, 640)}
	assertRoster(t, &r, entries, []uint64{3, 4, 5}, SourceFallback)

	r.GSI(true, at(700))
	assertRoster(t, &r, entries, []uint64{3, 4, 5}, SourceFallback)
}

func TestRosterFallbackWithoutGSIKeepsFloor(t *testing.T) {
	var r Roster
	r.GameStarted(at(100))
	entries := []steamclient.Entry{entry(1, 50), entry(2, 60), entry(3, 120)}
	assertRoster(t, &r, entries, []uint64{3}, SourceFallback)
}

func TestRosterMenuOnFirstPayloadSetsFloor(t *testing.T) {
	var r Roster
	r.GSI(false, at(100))
	r.GSI(true, at(200))
	entries := []steamclient.Entry{entry(1, 50), entry(2, 210), entry(3, 215)}
	assertRoster(t, &r, entries, []uint64{2, 3}, SourceGSI)
}

func TestRosterGameStoppedMidMatchKeepsLast(t *testing.T) {
	var r Roster
	r.GameStarted(at(0))
	r.GSI(true, at(10))
	assertRoster(t, &r, []steamclient.Entry{entry(1, 20)}, []uint64{1}, SourceGSI)
	r.GameStopped(at(500))
	if got := ids(r.Last()); !slices.Equal(got, []uint64{1}) {
		t.Fatalf("last = %v", got)
	}
}

func TestForGame(t *testing.T) {
	entries := []steamclient.Entry{
		entry(1, 0),
		{SteamID: 2, AppID: 570, At: at(0)},
		entry(3, 0),
	}
	if got := ids(ForGame(entries, 3, steamclient.CS2AppID)); !slices.Equal(got, []uint64{1}) {
		t.Fatalf("ForGame = %v", got)
	}
}
