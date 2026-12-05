package api

import (
	"errors"
	"net/http"
	"testing"
)

func faceitResponds(t *testing.T, status int, body string) *http.Request {
	t.Helper()
	var got http.Request
	useFaceitServer(t, func(w http.ResponseWriter, r *http.Request) {
		got = *r.Clone(r.Context())
		w.WriteHeader(status)
		w.Write([]byte(body))
	})
	return &got
}

func TestFaceitPlayerInternal(t *testing.T) {
	t.Setenv("FACEIT_API_KEY", "")
	req := faceitResponds(t, http.StatusOK, `{"result":"OK","payload":[{"id":"abc","nickname":"s1mple","avatar":"https://a/b.jpg","country":"ua","games":{"cs2":{"skill_level":10,"faceit_elo":"3150"}}}]}`)

	player, err := FaceitPlayer("76561198034202275")
	if err != nil {
		t.Fatal(err)
	}
	if req.URL.Path != "/api/users/v1/users" || req.URL.Query().Get("game_id") != "76561198034202275" || req.URL.Query().Get("game") != "cs2" {
		t.Errorf("request = %s", req.URL)
	}
	if player.Nickname != "s1mple" || player.Level != 10 || player.Elo != 3150 || player.Country != "ua" {
		t.Errorf("player = %+v", player)
	}
	if player.URL() != "https://www.faceit.com/en/players/s1mple" {
		t.Errorf("url = %s", player.URL())
	}
}

func TestFaceitPlayerOfficial(t *testing.T) {
	t.Setenv("FACEIT_API_KEY", "secret")
	req := faceitResponds(t, http.StatusOK, `{"player_id":"abc","nickname":"donk666","games":{"cs2":{"skill_level":10,"faceit_elo":4100}}}`)

	player, err := FaceitPlayer("76561198386265483")
	if err != nil {
		t.Fatal(err)
	}
	if req.URL.Path != "/data/v4/players" || req.URL.Query().Get("game_player_id") != "76561198386265483" {
		t.Errorf("request = %s", req.URL)
	}
	if req.Header.Get("Authorization") != "Bearer secret" {
		t.Errorf("authorization = %q", req.Header.Get("Authorization"))
	}
	if player.Nickname != "donk666" || player.Level != 10 || player.Elo != 4100 {
		t.Errorf("player = %+v", player)
	}
}

func TestFaceitPlayerNotFound(t *testing.T) {
	t.Setenv("FACEIT_API_KEY", "")
	faceitResponds(t, http.StatusOK, `{"result":"OK","payload":[]}`)
	if _, err := FaceitPlayer("76561198000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}

	faceitResponds(t, http.StatusNotFound, `{}`)
	if _, err := FaceitPlayer("76561198000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSteamMiniprofile(t *testing.T) {
	var path string
	useSteamServer(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Write([]byte(`{"level":28,"level_class":"friendPlayerLevel lvl_20","avatar_url":"https://avatars/x_full.jpg","persona_name":"123"}`))
	})

	profile, err := SteamMiniprofile("76561198034202275")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/miniprofile/73936547/json" {
		t.Errorf("path = %s", path)
	}
	if profile.Name != "123" || profile.Level != 28 || profile.Avatar != "https://avatars/x_full.jpg" {
		t.Errorf("profile = %+v", profile)
	}

	if _, err := SteamMiniprofile("garbage"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
