//go:build windows

package steamclient

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	steamKey         = `Software\Valve\Steam`
	activeProcessKey = `Software\Valve\Steam\ActiveProcess`

	clientVersion  = "SteamClient021"
	friendsVersion = "SteamFriends017"

	clientCreateSteamPipe     = 0
	clientBReleaseSteamPipe   = 1
	clientConnectToGlobalUser = 2
	clientReleaseUser         = 4
	clientGetISteamFriends    = 8

	friendsGetCoplayFriendCount = 50
	friendsGetCoplayFriend      = 51
	friendsGetFriendCoplayTime  = 52
	friendsGetFriendCoplayGame  = 53

	loadWithAlteredSearchPath = 0x8
	maxCoplayEntries          = 10000
)

var (
	loadLibraryExW = syscall.NewLazyDLL("kernel32.dll").NewProc("LoadLibraryExW")

	loadOnce        sync.Once
	createInterface uintptr
	loadErr         error
)

type Client struct {
	client  uintptr
	pipe    uintptr
	user    uintptr
	friends uintptr
	pid     uint32
	self    uint64
	out     *uint64
}

func Open() (*Client, error) {
	pid, err := regDWORD(activeProcessKey, "pid")
	if err != nil || pid == 0 {
		return nil, ErrNotRunning
	}
	if !processAlive(pid) {
		return nil, ErrNotRunning
	}
	account, err := regDWORD(activeProcessKey, "ActiveUser")
	if err != nil || account == 0 {
		return nil, ErrSignedOut
	}

	loadOnce.Do(load)
	if loadErr != nil {
		return nil, loadErr
	}

	name, _ := syscall.BytePtrFromString(clientVersion)
	client, _, _ := syscall.SyscallN(createInterface, uintptr(unsafe.Pointer(name)), 0)
	runtime.KeepAlive(name)
	if client == 0 {
		return nil, fmt.Errorf("steamclient: %s not available", clientVersion)
	}

	c := &Client{client: client, pid: pid, self: SteamID64(account), out: new(uint64)}
	c.pipe = uintptr(uint32(vcall(client, clientCreateSteamPipe)))
	if c.pipe == 0 {
		return nil, ErrNotRunning
	}
	c.user = uintptr(uint32(vcall(client, clientConnectToGlobalUser, c.pipe)))
	if c.user == 0 {
		c.Close()
		return nil, ErrSignedOut
	}

	version, _ := syscall.BytePtrFromString(friendsVersion)
	c.friends = vcall(client, clientGetISteamFriends, c.user, c.pipe, uintptr(unsafe.Pointer(version)))
	runtime.KeepAlive(version)
	if c.friends == 0 {
		c.Close()
		return nil, fmt.Errorf("steamclient: %s not available", friendsVersion)
	}
	return c, nil
}

func load() {
	path, err := regString(activeProcessKey, "SteamClientDll64")
	if err != nil || path == "" {
		loadErr = fmt.Errorf("steamclient: SteamClientDll64 not in registry: %w", ErrNotRunning)
		return
	}
	wide, err := syscall.UTF16PtrFromString(filepath.Clean(path))
	if err != nil {
		loadErr = err
		return
	}
	handle, _, callErr := loadLibraryExW.Call(uintptr(unsafe.Pointer(wide)), 0, loadWithAlteredSearchPath)
	if handle == 0 {
		loadErr = fmt.Errorf("steamclient: load %s: %w", path, callErr)
		return
	}
	createInterface, err = syscall.GetProcAddress(syscall.Handle(handle), "CreateInterface")
	if err != nil {
		loadErr = fmt.Errorf("steamclient: CreateInterface: %w", err)
	}
}

func (c *Client) Self() uint64 {
	return c.self
}

func (c *Client) Alive() bool {
	pid, err := regDWORD(activeProcessKey, "pid")
	if err != nil || pid != c.pid || !processAlive(pid) {
		return false
	}
	account, err := regDWORD(activeProcessKey, "ActiveUser")
	return err == nil && SteamID64(account) == c.self
}

func (c *Client) Entries() ([]Entry, error) {
	count := int32(vcall(c.friends, friendsGetCoplayFriendCount))
	if count < 0 || count > maxCoplayEntries {
		return nil, fmt.Errorf("steamclient: coplay count %d: %w", count, ErrLayout)
	}

	entries := make([]Entry, 0, count)
	for i := range count {
		*c.out = 0
		vcall(c.friends, friendsGetCoplayFriend, uintptr(unsafe.Pointer(c.out)), uintptr(i))
		id := *c.out
		if id == 0 {
			continue
		}
		if !validIndividual(id) {
			return nil, fmt.Errorf("steamclient: coplay entry %d is %d: %w", i, id, ErrLayout)
		}
		stamp := uint32(vcall(c.friends, friendsGetFriendCoplayTime, uintptr(id)))
		app := uint32(vcall(c.friends, friendsGetFriendCoplayGame, uintptr(id)))
		entries = append(entries, Entry{SteamID: id, AppID: app, At: time.Unix(int64(stamp), 0)})
	}
	return entries, nil
}

func (c *Client) Close() {
	if c.user != 0 {
		vcall(c.client, clientReleaseUser, c.pipe, c.user)
		c.user = 0
	}
	if c.pipe != 0 {
		vcall(c.client, clientBReleaseSteamPipe, c.pipe)
		c.pipe = 0
	}
	c.friends = 0
}

func vcall(object uintptr, index int, args ...uintptr) uintptr {
	table := readPointer(object)
	fn := readPointer(table + uintptr(index)*unsafe.Sizeof(uintptr(0)))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{object}, args...)...)
	return r
}

func readPointer(address uintptr) uintptr {
	return **(**uintptr)(unsafe.Pointer(&address))
}

func GameRunning() (bool, error) {
	return processRunning("cs2.exe")
}

func SteamPath() (string, error) {
	path, err := regString(steamKey, "SteamPath")
	if err != nil {
		return "", fmt.Errorf("steamclient: SteamPath: %w", err)
	}
	return filepath.Clean(path), nil
}

func processRunning(exe string) (bool, error) {
	found := false
	err := eachProcess(func(entry *syscall.ProcessEntry32) bool {
		found = strings.EqualFold(syscall.UTF16ToString(entry.ExeFile[:]), exe)
		return !found
	})
	return found, err
}

func processAlive(pid uint32) bool {
	found := false
	eachProcess(func(entry *syscall.ProcessEntry32) bool {
		found = entry.ProcessID == pid
		return !found
	})
	return found
}

func eachProcess(visit func(*syscall.ProcessEntry32) bool) error {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return fmt.Errorf("process snapshot: %w", err)
	}
	defer syscall.CloseHandle(snapshot)

	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = syscall.Process32First(snapshot, &entry); err == nil; err = syscall.Process32Next(snapshot, &entry) {
		if !visit(&entry) {
			return nil
		}
	}
	return nil
}

func openKey(path string) (syscall.Handle, error) {
	var key syscall.Handle
	wide, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, wide, 0, syscall.KEY_READ, &key); err != nil {
		return 0, err
	}
	return key, nil
}

func queryValue(path, name string) (uint32, []byte, error) {
	key, err := openKey(path)
	if err != nil {
		return 0, nil, err
	}
	defer syscall.RegCloseKey(key)

	wide, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, nil, err
	}
	var kind, size uint32
	if err := syscall.RegQueryValueEx(key, wide, nil, &kind, nil, &size); err != nil {
		return 0, nil, err
	}
	if size == 0 {
		return kind, nil, nil
	}
	buf := make([]byte, size)
	if err := syscall.RegQueryValueEx(key, wide, nil, &kind, &buf[0], &size); err != nil {
		return 0, nil, err
	}
	return kind, buf[:size], nil
}

func regDWORD(path, name string) (uint32, error) {
	kind, buf, err := queryValue(path, name)
	if err != nil {
		return 0, err
	}
	if kind != syscall.REG_DWORD || len(buf) < 4 {
		return 0, fmt.Errorf("%s\\%s is not a DWORD", path, name)
	}
	return *(*uint32)(unsafe.Pointer(&buf[0])), nil
}

func regString(path, name string) (string, error) {
	kind, buf, err := queryValue(path, name)
	if err != nil {
		return "", err
	}
	if kind != syscall.REG_SZ && kind != syscall.REG_EXPAND_SZ {
		return "", fmt.Errorf("%s\\%s is not a string", path, name)
	}
	if len(buf) < 2 {
		return "", nil
	}
	wide := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[0])), len(buf)/2)
	return syscall.UTF16ToString(wide), nil
}
