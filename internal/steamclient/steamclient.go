package steamclient

import (
	"errors"
	"strconv"
	"time"
)

const (
	CS2AppID      = 730
	steamID64Base = 76561197960265728
)

var (
	ErrUnsupported = errors.New("reading the Steam client needs Windows")
	ErrNotRunning  = errors.New("Steam is not running")
	ErrSignedOut   = errors.New("no user is signed in to Steam")
	ErrLayout      = errors.New("unexpected Steam interface layout")
)

type Entry struct {
	SteamID uint64
	AppID   uint32
	At      time.Time
}

func (e Entry) ID() string {
	return strconv.FormatUint(e.SteamID, 10)
}

func SteamID64(accountID uint32) uint64 {
	return steamID64Base + uint64(accountID)
}

func AccountID(steamID uint64) uint32 {
	return uint32(steamID - steamID64Base)
}

func validIndividual(steamID uint64) bool {
	return steamID>>56 == 1 && (steamID>>52)&0xF == 1
}
