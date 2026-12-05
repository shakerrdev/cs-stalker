package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

var CommunityBaseURL = "https://steamcommunity.com"

const steamID64Base = 76561197960265728

type Miniprofile struct {
	Name   string `json:"persona_name"`
	Avatar string `json:"avatar_url"`
	Level  int    `json:"level"`
}

func SteamMiniprofile(steam64id string) (Miniprofile, error) {
	id, err := strconv.ParseUint(steam64id, 10, 64)
	if err != nil || id < steamID64Base {
		return Miniprofile{}, fmt.Errorf("SteamMiniprofile: bad id %q: %w", steam64id, ErrNotFound)
	}
	account := strconv.FormatUint(id-steamID64Base, 10)

	res, err := steamClient.Get(CommunityBaseURL + "/miniprofile/" + account + "/json")
	if err != nil {
		return Miniprofile{}, fmt.Errorf("SteamMiniprofile: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Miniprofile{}, fmt.Errorf("SteamMiniprofile: %s", res.Status)
	}

	var profile Miniprofile
	if err := json.NewDecoder(res.Body).Decode(&profile); err != nil {
		return Miniprofile{}, fmt.Errorf("SteamMiniprofile: decode: %w", err)
	}
	if profile.Name == "" {
		return Miniprofile{}, fmt.Errorf("SteamMiniprofile: %s: %w", steam64id, ErrNotFound)
	}
	return profile, nil
}
