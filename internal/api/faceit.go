package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
)

var (
	FaceitBaseURL     = "https://www.faceit.com"
	FaceitOpenBaseURL = "https://open.faceit.com"
)

type Faceit struct {
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar,omitempty"`
	Country  string `json:"country,omitempty"`
	Level    int    `json:"level,omitempty"`
	Elo      int    `json:"elo,omitempty"`
}

func (f Faceit) URL() string {
	return "https://www.faceit.com/en/players/" + url.PathEscape(f.Nickname)
}

type flexInt int

func (n *flexInt) UnmarshalJSON(data []byte) error {
	data = bytes.Trim(data, `"`)
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	v, err := strconv.ParseFloat(string(data), 64)
	if err != nil {
		return nil
	}
	*n = flexInt(v)
	return nil
}

type faceitUser struct {
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	Country  string `json:"country"`
	Games    map[string]struct {
		SkillLevel flexInt `json:"skill_level"`
		FaceitElo  flexInt `json:"faceit_elo"`
	} `json:"games"`
}

func FaceitPlayer(steam64id string) (Faceit, error) {
	var req *http.Request
	var err error
	if key := os.Getenv("FACEIT_API_KEY"); key != "" {
		params := url.Values{"game": {"cs2"}, "game_player_id": {steam64id}}
		req, err = http.NewRequest(http.MethodGet, FaceitOpenBaseURL+"/data/v4/players?"+params.Encode(), nil)
		if err == nil {
			req.Header.Set("Authorization", "Bearer "+key)
		}
	} else {
		params := url.Values{"game": {"cs2"}, "game_id": {steam64id}}
		req, err = http.NewRequest(http.MethodGet, FaceitBaseURL+"/api/users/v1/users?"+params.Encode(), nil)
	}
	if err != nil {
		return Faceit{}, fmt.Errorf("FaceitPlayer: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	res, err := faceitClient.Do(req)
	if err != nil {
		return Faceit{}, fmt.Errorf("FaceitPlayer: %w", err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Faceit{}, fmt.Errorf("FaceitPlayer: %s: %w", steam64id, ErrNotFound)
	default:
		return Faceit{}, fmt.Errorf("FaceitPlayer: %s", res.Status)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return Faceit{}, fmt.Errorf("FaceitPlayer: %w", err)
	}
	user, err := decodeFaceitUser(body)
	if err != nil {
		return Faceit{}, fmt.Errorf("FaceitPlayer: %w", err)
	}
	if user.Nickname == "" {
		return Faceit{}, fmt.Errorf("FaceitPlayer: %s: %w", steam64id, ErrNotFound)
	}

	profile := Faceit{Nickname: user.Nickname, Avatar: user.Avatar, Country: user.Country}
	if game, ok := user.Games["cs2"]; ok {
		profile.Level, profile.Elo = int(game.SkillLevel), int(game.FaceitElo)
	}
	return profile, nil
}

func decodeFaceitUser(body []byte) (faceitUser, error) {
	var envelope struct {
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return faceitUser{}, fmt.Errorf("decode: %w", err)
	}
	data := bytes.TrimSpace(envelope.Payload)
	if len(data) == 0 {
		data = body
	}

	var user faceitUser
	if data[0] == '[' {
		var users []faceitUser
		if err := json.Unmarshal(data, &users); err != nil {
			return faceitUser{}, fmt.Errorf("decode: %w", err)
		}
		if len(users) > 0 {
			user = users[0]
		}
		return user, nil
	}
	if err := json.Unmarshal(data, &user); err != nil {
		return faceitUser{}, fmt.Errorf("decode: %w", err)
	}
	return user, nil
}
