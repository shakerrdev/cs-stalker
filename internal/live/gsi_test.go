package live

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGSIPayloadView(t *testing.T) {
	body := `{
		"provider": {"steamid": "76561198000000001"},
		"map": {"mode": "competitive", "name": "de_ancient", "phase": "live", "round": 12,
			"team_ct": {"score": 7}, "team_t": {"score": 5}},
		"player": {"steamid": "76561198000000001", "team": "CT"},
		"auth": {"token": "cs-stalker-live"}
	}`
	var payload GSIPayload
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatal(err)
	}
	view := payload.View()
	if view == nil || view.Map != "de_ancient" || view.CT != 7 || view.T != 5 || view.Team != "CT" {
		t.Fatalf("view = %+v", view)
	}

	payload.Player.SteamID = "76561198000000002"
	if view := payload.View(); view.Team != "" {
		t.Fatalf("spectated player's team leaked: %q", view.Team)
	}

	var menu GSIPayload
	if err := json.Unmarshal([]byte(`{"provider": {"steamid": "1"}}`), &menu); err != nil {
		t.Fatal(err)
	}
	if menu.View() != nil {
		t.Fatal("menu payload should have no map")
	}
}

func TestCS2ConfigDirFromLibraryFolders(t *testing.T) {
	steam := t.TempDir()
	library := t.TempDir()
	cfg := filepath.Join(library, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	vdf := `"libraryfolders"
{
	"0"
	{
		"path"		"` + strings.ReplaceAll(steam, `\`, `\\`) + `"
	}
	"1"
	{
		"path"		"` + strings.ReplaceAll(library, `\`, `\\`) + `"
		"apps" { "730" "1" }
	}
}`
	if err := os.MkdirAll(filepath.Join(steam, "steamapps"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := CS2ConfigDir(steam)
	if err != nil || got != cfg {
		t.Fatalf("CS2ConfigDir = %q, %v; want %q", got, err, cfg)
	}

	path, changed, err := InstallGSI(got, 3730)
	if err != nil || !changed {
		t.Fatalf("InstallGSI = %v, %v", changed, err)
	}
	content, _ := os.ReadFile(path)
	if !strings.Contains(string(content), "http://127.0.0.1:3730/gsi") {
		t.Fatalf("config missing uri:\n%s", content)
	}
	if _, changed, _ := InstallGSI(got, 3730); changed {
		t.Fatal("second install rewrote an identical file")
	}
}

func TestCS2ConfigDirMissing(t *testing.T) {
	if _, err := CS2ConfigDir(t.TempDir()); err != ErrCS2NotFound {
		t.Fatalf("err = %v", err)
	}
}
