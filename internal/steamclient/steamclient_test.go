package steamclient

import "testing"

func TestAccountIDRoundTrip(t *testing.T) {
	const id = uint64(76561198034202275)
	if got := SteamID64(AccountID(id)); got != id {
		t.Fatalf("SteamID64(AccountID(%d)) = %d", id, got)
	}
	if got := AccountID(id); got != 73936547 {
		t.Fatalf("AccountID = %d, want 73936547", got)
	}
}

func TestValidIndividual(t *testing.T) {
	cases := map[uint64]bool{
		76561198034202275:  true,
		76561197960265728:  true,
		103582791429521412: false,
		0:                  false,
		1:                  false,
	}
	for id, want := range cases {
		if got := validIndividual(id); got != want {
			t.Errorf("validIndividual(%d) = %v, want %v", id, got, want)
		}
	}
}
