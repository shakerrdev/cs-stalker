package live

import (
	"encoding/json"
	"errors"
	"log"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/shakerrdev/cs-stalker/internal/api"
	"github.com/shakerrdev/cs-stalker/internal/steamclient"
)

const (
	PhaseClosed = "closed"
	PhaseSteam  = "steam"
	PhaseMenu   = "menu"
	PhaseMatch  = "match"
)

type Player struct {
	SteamID string            `json:"steamId"`
	SeenAt  int64             `json:"seenAt"`
	Party   int               `json:"party,omitempty"`
	Steam   *SteamView        `json:"steam,omitempty"`
	Leetify *LeetifyView      `json:"leetify,omitempty"`
	Faceit  *FaceitView       `json:"faceit,omitempty"`
	Pending []string          `json:"pending,omitempty"`
	Errors  map[string]string `json:"errors,omitempty"`
}

type State struct {
	Phase      string   `json:"phase"`
	CS2        bool     `json:"cs2"`
	SteamError string   `json:"steamError,omitempty"`
	Self       string   `json:"self,omitempty"`
	GSISeen    bool     `json:"gsiSeen"`
	GSI        *GSIView `json:"gsi,omitempty"`
	Source     string   `json:"source,omitempty"`
	LastMatch  bool     `json:"lastMatch"`
	Players    []Player `json:"players"`
}

type App struct {
	mu       sync.Mutex
	roster   Roster
	running  bool
	steamErr string
	self     string
	gsi      *GSIView

	lookups *Lookups
	hub     *Hub
	now     func() time.Time
}

func NewApp(fetchers []Fetcher) *App {
	a := &App{hub: NewHub(), now: time.Now}
	a.lookups = NewLookups(fetchers, 8, a.publish)
	return a
}

func (a *App) GameStarted(at time.Time) {
	a.update(func() {
		a.running = true
		a.roster.GameStarted(at)
	})
}

func (a *App) GameAlreadyRunning() {
	a.update(func() { a.running = true })
}

func (a *App) GameStopped(at time.Time) {
	a.update(func() {
		a.running = false
		a.gsi = nil
		a.roster.GameStopped(at)
	})
}

func (a *App) Poll(self uint64, entries []steamclient.Entry, err error) {
	a.update(func() {
		if err != nil {
			a.steamErr = err.Error()
			return
		}
		a.steamErr = ""
		if self != 0 {
			a.self = strconv.FormatUint(self, 10)
		}
		a.roster.Update(ForGame(entries, self, steamclient.CS2AppID))
		current, _ := a.roster.Current()
		a.lookups.Want(entryIDs(current))
	})
}

func (a *App) ServeGSI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var payload GSIPayload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&payload); err != nil {
		http.Error(w, "bad payload", http.StatusBadRequest)
		return
	}
	if payload.Auth.Token != GSIToken {
		http.Error(w, "bad token", http.StatusForbidden)
		return
	}

	a.update(func() {
		view := payload.View()
		if (view == nil) != (a.gsi == nil) {
			if view != nil {
				log.Printf("joined %s", view.Map)
			} else {
				log.Printf("left the map")
			}
		}
		a.gsi = view
		a.running = true
		if a.self == "" && api.IsSteam64(payload.Provider.SteamID) {
			a.self = payload.Provider.SteamID
		}
		a.roster.GSI(view != nil, a.now())
	})
	w.WriteHeader(http.StatusOK)
}

func (a *App) ServeState(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	state := a.state()
	a.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(state)
}

func (a *App) Events() http.Handler {
	return a.hub
}

func (a *App) update(change func()) {
	a.mu.Lock()
	change()
	a.mu.Unlock()
	a.publish()
}

func (a *App) publish() {
	a.mu.Lock()
	state := a.state()
	a.mu.Unlock()
	body, err := json.Marshal(state)
	if err != nil {
		log.Printf("marshal state: %v", err)
		return
	}
	a.hub.Publish(body)
}

func (a *App) state() State {
	s := State{
		CS2:        a.running,
		SteamError: a.steamErr,
		Self:       a.self,
		GSISeen:    a.roster.gsiSeen,
		GSI:        a.gsi,
		Players:    []Player{},
	}
	current, source := a.roster.Current()
	switch {
	case !a.running:
		s.Phase = PhaseClosed
	case a.steamErr != "":
		s.Phase = PhaseSteam
	case a.roster.InMatch():
		s.Phase = PhaseMatch
	default:
		s.Phase = PhaseMenu
	}

	entries := current
	if s.Phase == PhaseMatch {
		s.Source = source
	} else if len(entries) == 0 {
		entries = a.roster.Last()
	}
	s.LastMatch = s.Phase != PhaseMatch && len(entries) > 0
	s.Players = a.players(entries)
	return s
}

func (a *App) players(entries []steamclient.Entry) []Player {
	players := make([]Player, 0, len(entries))
	roster := entryIDs(entries)
	teammates := make(map[string][]string)
	for i, entry := range entries {
		player := Player{SteamID: roster[i], SeenAt: entry.At.Unix()}
		outcomes := a.lookups.Get(player.SteamID)
		for _, name := range slices.Sorted(maps.Keys(outcomes)) {
			outcome := outcomes[name]
			switch {
			case outcome.Pending:
				player.Pending = append(player.Pending, name)
			case outcome.Err != nil && outcome.Value == nil:
				if player.Errors == nil {
					player.Errors = make(map[string]string)
				}
				player.Errors[name] = describe(outcome.Err)
			}
			switch value := outcome.Value.(type) {
			case SteamView:
				player.Steam = &value
			case LeetifyView:
				player.Leetify = &value
				teammates[player.SteamID] = value.Teammates
			case FaceitView:
				player.Faceit = &value
			}
		}
		players = append(players, player)
	}

	parties := Parties(roster, teammates)
	for i := range players {
		players[i].Party = parties[players[i].SteamID]
	}
	return players
}

func describe(err error) string {
	switch {
	case errors.Is(err, api.ErrNotFound):
		return "no profile"
	case errors.Is(err, api.ErrHidden):
		return "private"
	}
	return "lookup failed"
}

func entryIDs(entries []steamclient.Entry) []string {
	ids := make([]string, len(entries))
	for i, entry := range entries {
		ids[i] = entry.ID()
	}
	return ids
}
