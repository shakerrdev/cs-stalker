package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"time"

	csstalker "github.com/shakerrdev/cs-stalker"
	"github.com/shakerrdev/cs-stalker/internal/live"
	"github.com/shakerrdev/cs-stalker/internal/steamclient"
)

const pollInterval = 2 * time.Second

func main() {
	port := flag.Int("port", 3730, "port for the page and for CS2's game state integration")
	noBrowser := flag.Bool("no-browser", false, "don't open the page in the browser on start")
	probe := flag.Bool("probe", false, "print Steam's recently-played-with list and exit")
	cfgDir := flag.String("cs2-cfg", "", "CS2 cfg folder to install the GSI config into (found automatically)")
	flag.Parse()

	runtime.LockOSThread()

	if runtime.GOOS != "windows" {
		log.Fatal("cs-stalker-live reads the Steam client on Windows and needs to run there")
	}
	if *probe {
		os.Exit(runProbe())
	}

	installGSI(*cfgDir, *port)

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listen on %s (already running?): %v", addr, err)
	}
	app := live.NewApp(live.DefaultFetchers())
	go func() {
		log.Fatal(http.Serve(listener, app.Handler(csstalker.SairaFont)))
	}()

	url := "http://" + addr
	log.Printf("page at %s", url)
	if !*noBrowser {
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start(); err != nil {
			log.Printf("open browser: %v", err)
		}
	}

	poll(app)
}

func poll(app *live.App) {
	var client *steamclient.Client
	first, wasRunning := true, false
	lastErr := ""
	report := func(err error) {
		app.Poll(0, nil, err)
		if err.Error() != lastErr {
			log.Printf("steam: %v", err)
			lastErr = err.Error()
		}
	}

	for ; ; time.Sleep(pollInterval) {
		now := time.Now()
		running, err := steamclient.GameRunning()
		if err != nil {
			log.Printf("process list: %v", err)
			continue
		}
		switch {
		case running && !wasRunning && first:
			log.Print("CS2 is already running")
			app.GameAlreadyRunning()
		case running && !wasRunning:
			log.Print("CS2 started")
			app.GameStarted(now)
		case !running && wasRunning:
			log.Print("CS2 closed")
			app.GameStopped(now)
		}
		first, wasRunning = false, running

		if !running {
			if client != nil {
				client.Close()
				client = nil
			}
			continue
		}

		if client != nil && !client.Alive() {
			client.Close()
			client = nil
		}
		if client == nil {
			if client, err = steamclient.Open(); err != nil {
				client = nil
				report(err)
				continue
			}
			log.Printf("attached to Steam as %d", client.Self())
			lastErr = ""
		}

		entries, err := client.Entries()
		if err != nil {
			client.Close()
			client = nil
			report(err)
			continue
		}
		app.Poll(client.Self(), entries, nil)
	}
}

func installGSI(dir string, port int) {
	if dir == "" {
		steam, err := steamclient.SteamPath()
		if err != nil {
			log.Printf("GSI config not installed, Steam not found: %v", err)
			return
		}
		if dir, err = live.CS2ConfigDir(steam); err != nil {
			log.Printf("GSI config not installed: %v (pass -cs2-cfg)", err)
			return
		}
	}
	path, changed, err := live.InstallGSI(dir, port)
	switch {
	case err != nil:
		log.Printf("GSI config not installed: %v", err)
	case changed:
		log.Printf("installed %s; restart CS2 if it is running so it loads it", path)
	}
}

func runProbe() int {
	client, err := steamclient.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "open steam client:", err)
		if errors.Is(err, steamclient.ErrLayout) {
			fmt.Fprintln(os.Stderr, "the interface layout may have changed in a Steam update")
		}
		return 1
	}
	defer client.Close()

	entries, err := client.Entries()
	if err != nil {
		fmt.Fprintln(os.Stderr, "read coplay list:", err)
		return 1
	}
	slices.SortFunc(entries, func(a, b steamclient.Entry) int { return b.At.Compare(a.At) })

	fmt.Printf("signed in as %d, %d entries\n", client.Self(), len(entries))
	for _, entry := range entries {
		marker := ""
		if entry.SteamID == client.Self() {
			marker = " (you)"
		}
		fmt.Printf("%s  app %-7d %d%s\n", entry.At.Format("2006-01-02 15:04:05"), entry.AppID, entry.SteamID, marker)
	}
	return 0
}
