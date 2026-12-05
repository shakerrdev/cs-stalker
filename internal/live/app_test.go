package live

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shakerrdev/cs-stalker/internal/api"
	"github.com/shakerrdev/cs-stalker/internal/steamclient"
)

const (
	self  = uint64(76561198000000000)
	alice = uint64(76561198000000001)
	bob   = uint64(76561198000000002)
	carol = uint64(76561198000000003)
)

func fakeFetchers() []Fetcher {
	return []Fetcher{
		{Name: FetchSteam, Fetch: func(id string) (any, error) {
			return SteamView{Name: "name-" + id[len(id)-1:], Level: 10}, nil
		}},
		{Name: FetchLeetify, Fetch: func(id string) (any, error) {
			switch id {
			case "76561198000000001":
				return LeetifyView{Teammates: []string{"76561198000000002"}}, nil
			case "76561198000000003":
				return nil, api.ErrNotFound
			}
			return LeetifyView{}, nil
		}},
	}
}

func postGSI(t *testing.T, a *App, body string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	a.ServeGSI(rec, httptest.NewRequest(http.MethodPost, "/gsi", strings.NewReader(body)))
	return rec.Code
}

func TestAppMatchFlow(t *testing.T) {
	a := NewApp(fakeFetchers())
	a.GameStarted(at(0))
	a.now = func() time.Time { return at(10) }

	if code := postGSI(t, a, `{"provider":{"steamid":"76561198000000000"},"auth":{"token":"`+GSIToken+`"}}`); code != http.StatusOK {
		t.Fatalf("menu payload: %d", code)
	}
	if code := postGSI(t, a, `{"auth":{"token":"nope"}}`); code != http.StatusForbidden {
		t.Fatalf("bad token: %d", code)
	}

	a.now = func() time.Time { return at(100) }
	postGSI(t, a, `{"provider":{"steamid":"76561198000000000"},"map":{"name":"de_ancient","mode":"competitive"},"auth":{"token":"`+GSIToken+`"}}`)

	entries := []steamclient.Entry{
		entry(self, 110), entry(alice, 110), entry(bob, 111), entry(carol, 112),
		{SteamID: 76561198000000009, AppID: 570, At: at(113)},
	}
	a.Poll(self, entries, nil)

	waitFor(t, func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		for _, p := range a.state().Players {
			if len(p.Pending) > 0 {
				return false
			}
		}
		return true
	})

	a.mu.Lock()
	state := a.state()
	a.mu.Unlock()
	if state.Phase != PhaseMatch || state.Source != SourceGSI || state.GSI.Map != "de_ancient" || state.Self != "76561198000000000" {
		t.Fatalf("state = %+v", state)
	}
	if len(state.Players) != 3 {
		t.Fatalf("players = %+v", state.Players)
	}
	byID := map[string]Player{}
	for _, p := range state.Players {
		byID[p.SteamID] = p
	}
	if byID["76561198000000001"].Party != 1 || byID["76561198000000002"].Party != 1 || byID["76561198000000003"].Party != 0 {
		t.Fatalf("parties wrong: %+v", state.Players)
	}
	if byID["76561198000000003"].Errors["leetify"] != "no profile" || byID["76561198000000003"].Steam == nil {
		t.Fatalf("carol = %+v", byID["76561198000000003"])
	}

	a.now = func() time.Time { return at(2000) }
	postGSI(t, a, `{"provider":{"steamid":"76561198000000000"},"auth":{"token":"`+GSIToken+`"}}`)
	a.Poll(self, entries, nil)
	a.mu.Lock()
	state = a.state()
	a.mu.Unlock()
	if state.Phase != PhaseMenu || !state.LastMatch || len(state.Players) != 3 {
		t.Fatalf("after leaving: %+v", state)
	}

	a.GameStopped(at(3000))
	a.mu.Lock()
	state = a.state()
	a.mu.Unlock()
	if state.Phase != PhaseClosed || !state.LastMatch {
		t.Fatalf("after closing: %+v", state)
	}
}

func TestAppSteamError(t *testing.T) {
	a := NewApp(nil)
	a.GameAlreadyRunning()
	a.Poll(0, nil, steamclient.ErrNotRunning)
	a.mu.Lock()
	state := a.state()
	a.mu.Unlock()
	if state.Phase != PhaseSteam || state.SteamError == "" {
		t.Fatalf("state = %+v", state)
	}
}
