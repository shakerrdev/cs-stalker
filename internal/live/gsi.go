package live

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	GSIToken      = "cs-stalker-live"
	gsiConfigName = "gamestate_integration_cs_stalker_live.cfg"
)

type GSIPayload struct {
	Provider struct {
		SteamID string `json:"steamid"`
	} `json:"provider"`
	Map *struct {
		Mode   string `json:"mode"`
		Name   string `json:"name"`
		Phase  string `json:"phase"`
		Round  int    `json:"round"`
		TeamCT struct {
			Score int `json:"score"`
		} `json:"team_ct"`
		TeamT struct {
			Score int `json:"score"`
		} `json:"team_t"`
	} `json:"map"`
	Player *struct {
		SteamID string `json:"steamid"`
		Team    string `json:"team"`
	} `json:"player"`
	Auth struct {
		Token string `json:"token"`
	} `json:"auth"`
}

type GSIView struct {
	Map   string `json:"map,omitempty"`
	Mode  string `json:"mode,omitempty"`
	Phase string `json:"phase,omitempty"`
	Round int    `json:"round,omitempty"`
	CT    int    `json:"ct"`
	T     int    `json:"t"`
	Team  string `json:"team,omitempty"`
}

func (p GSIPayload) View() *GSIView {
	if p.Map == nil {
		return nil
	}
	view := &GSIView{
		Map:   p.Map.Name,
		Mode:  p.Map.Mode,
		Phase: p.Map.Phase,
		Round: p.Map.Round,
		CT:    p.Map.TeamCT.Score,
		T:     p.Map.TeamT.Score,
	}
	if p.Player != nil && p.Player.SteamID == p.Provider.SteamID {
		view.Team = p.Player.Team
	}
	return view
}

func GSIConfig(port int) string {
	return fmt.Sprintf(`"cs-stalker live"
{
	"uri"       "http://127.0.0.1:%d/gsi"
	"timeout"   "5.0"
	"buffer"    "0.1"
	"throttle"  "0.5"
	"heartbeat" "5.0"
	"auth"
	{
		"token" "%s"
	}
	"data"
	{
		"provider"  "1"
		"map"       "1"
		"round"     "1"
		"player_id" "1"
	}
}
`, port, GSIToken)
}

var libraryPathPattern = regexp.MustCompile(`"path"\s+"((?:[^"\\]|\\.)*)"`)

func libraryFolders(steamPath string) []string {
	folders := []string{steamPath}
	vdf, err := os.ReadFile(filepath.Join(steamPath, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		return folders
	}
	for _, match := range libraryPathPattern.FindAllSubmatch(vdf, -1) {
		path := strings.ReplaceAll(string(match[1]), `\\`, `\`)
		path = filepath.Clean(filepath.FromSlash(path))
		if !strings.EqualFold(path, filepath.Clean(steamPath)) {
			folders = append(folders, path)
		}
	}
	return folders
}

var ErrCS2NotFound = errors.New("CS2 install not found")

func CS2ConfigDir(steamPath string) (string, error) {
	for _, library := range libraryFolders(steamPath) {
		dir := filepath.Join(library, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir, nil
		}
	}
	return "", ErrCS2NotFound
}

func InstallGSI(cfgDir string, port int) (string, bool, error) {
	path := filepath.Join(cfgDir, gsiConfigName)
	content := []byte(GSIConfig(port))
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, content) {
		return path, false, nil
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return path, false, fmt.Errorf("write %s: %w", path, err)
	}
	return path, true, nil
}
