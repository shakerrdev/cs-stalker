package live

import (
	"maps"
	"testing"
)

func TestParties(t *testing.T) {
	roster := []string{"a", "b", "c", "d", "e", "f"}
	teammates := map[string][]string{
		"a": {"c", "outsider"},
		"c": {"e"},
		"d": {"f"},
		"b": {"zzz"},
	}
	got := Parties(roster, teammates)
	want := map[string]int{"a": 1, "c": 1, "e": 1, "d": 2, "f": 2}
	if !maps.Equal(got, want) {
		t.Fatalf("Parties = %v, want %v", got, want)
	}
}

func TestPartiesOneSidedListing(t *testing.T) {
	got := Parties([]string{"x", "y"}, map[string][]string{"y": {"x"}})
	if got["x"] != 1 || got["y"] != 1 {
		t.Fatalf("Parties = %v", got)
	}
}
