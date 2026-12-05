package live

import (
	"strings"

	"github.com/shakerrdev/cs-stalker/internal/api"
)

const (
	FetchSteam   = "steam"
	FetchLeetify = "leetify"
	FetchFaceit  = "faceit"
)

type SteamView struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar,omitempty"`
	Level  int    `json:"level"`
}

type LeetifyView struct {
	Name        string   `json:"name,omitempty"`
	Premier     *int     `json:"premier,omitempty"`
	Rating      *float64 `json:"rating,omitempty"`
	Aim         float64  `json:"aim"`
	Positioning float64  `json:"positioning"`
	Utility     float64  `json:"utility"`
	Clutch      float64  `json:"clutch"`
	Opening     float64  `json:"opening"`
	Matches     int      `json:"matches"`
	Winrate     float64  `json:"winrate"`
	Private     bool     `json:"private,omitempty"`
	Bans        []string `json:"bans,omitempty"`
	FaceitLevel *int     `json:"faceitLevel,omitempty"`
	FaceitElo   *int     `json:"faceitElo,omitempty"`
	Teammates   []string `json:"-"`
}

type FaceitView struct {
	Nickname string `json:"nickname"`
	Level    int    `json:"level,omitempty"`
	Elo      int    `json:"elo,omitempty"`
	URL      string `json:"url"`
}

func DefaultFetchers() []Fetcher {
	return []Fetcher{
		{Name: FetchSteam, Fetch: fetchSteam},
		{Name: FetchLeetify, Fetch: fetchLeetify},
		{Name: FetchFaceit, Fetch: fetchFaceit},
	}
}

func fetchSteam(id string) (any, error) {
	profile, err := api.SteamMiniprofile(id)
	if err != nil {
		return nil, err
	}
	return SteamView{Name: profile.Name, Avatar: profile.Avatar, Level: profile.Level}, nil
}

func fetchLeetify(id string) (any, error) {
	profile, err := api.LeetifyProfile(id)
	if err != nil {
		return nil, err
	}
	return leetifyView(profile), nil
}

func leetifyView(profile api.Leetify) LeetifyView {
	view := LeetifyView{
		Name:        profile.Name,
		Premier:     profile.Ranks.Premier,
		Rating:      profile.Ranks.Leetify,
		Aim:         profile.Rating.Aim,
		Positioning: profile.Rating.Positioning,
		Utility:     profile.Rating.Utility,
		Clutch:      profile.Rating.Clutch,
		Opening:     profile.Rating.Opening,
		Matches:     profile.TotalMatches,
		Winrate:     profile.Winrate,
		Private:     profile.PrivacyMode != "" && profile.PrivacyMode != "public",
		FaceitLevel: profile.Ranks.Faceit,
		FaceitElo:   profile.Ranks.FaceitElo,
	}
	for _, ban := range profile.Bans {
		view.Bans = append(view.Bans, strings.ToUpper(ban.Platform))
	}
	for _, mate := range profile.RecentTeammates {
		view.Teammates = append(view.Teammates, mate.Steam64ID)
	}
	return view
}

func fetchFaceit(id string) (any, error) {
	player, err := api.FaceitPlayer(id)
	if err != nil {
		return nil, err
	}
	return FaceitView{Nickname: player.Nickname, Level: player.Level, Elo: player.Elo, URL: player.URL()}, nil
}
