# cs-stalker

Look up a Counter-Strike player by their Steam profile and see their Steam and Leetify data: bans, ranks, ratings, stats, recent matches and who they play with.

Search from the home page with a profile link, custom URL or Steam64 ID. Every player has a page at `/player/<Steam64 ID>` that can be bookmarked or shared, and teammates link to their own pages.

## Running

Needs Go 1.24+. PostgreSQL 13+ is optional: without database settings the app runs without one, which is enough for lookups since nothing is stored yet.

```sh
cp .env.example .env
go run ./cmd/cs-stalker
```

`make run` does the same, and `task watch` restarts the server whenever a Go, HTML or CSS file changes. The server listens on http://localhost:8085 and, with a database configured, creates or updates its tables on startup.

## Live match lookup

`cs-stalker-live` is a separate Windows program that shows everyone on your current CS2 server, with their Steam, Leetify and FACEIT data, on a page at http://127.0.0.1:3730 that updates by itself.

```sh
make live            # builds cs-stalker-live.exe, also from Linux or macOS
cs-stalker-live.exe  # opens the page; -no-browser, -port, -cs2-cfg and -probe are optional
```

It needs no API keys and nothing else installed. `LEETIFY_API_KEY` is used when set, and `FACEIT_API_KEY` switches FACEIT lookups to FACEIT's official API; without it the tool uses the endpoint faceit.com's own site calls.

How it works:

- **Players.** CS2 reports everyone you share a server with to Steam, which keeps them in its "recently played with" list. The tool loads `steamclient64.dll` (path from `HKCU\Software\Valve\Steam\ActiveProcess`) and reads that list through `SteamClient021` and `SteamFriends017` (`GetCoplayFriendCount`, `GetCoplayFriend`, `GetFriendCoplayTime`, `GetFriendCoplayGame`), keeping CS2 entries and dropping your own. It calls these by their position in Valve's public headers from a process that is not a game, which is unofficial use. Steam leaves out your friends and gives no teams. It reads only while CS2 is open, every 2 seconds; CS2 itself is only seen in the process list, no handle to it is opened.
- **Current match.** A stamp means "last played together" and is rewritten when you leave, so the newest entries are not enough. On start the tool writes `gamestate_integration_cs_stalker_live.cfg` into CS2's cfg folder, and CS2 then posts its state to `/gsi`. A `map` block appearing means you joined a server, its disappearance means you left. The roster is every entry stamped after a floor: the time CS2 started, then 20 seconds after each time you leave a map. Players from the previous match who get stamped late are left out unless they were stamped after the first new player. When the tool starts mid-match, or CS2 has not loaded the cfg yet (restart CS2 once after the first run), it takes the newest run of entries stamped within 90 seconds of each other and says so on the page.
- **Lookups.** For each player, eight workers fetch the Steam miniprofile (name, avatar, level), the Leetify profile (Premier, ratings, bans, recent teammates) and the FACEIT profile. Results are cached for 30 minutes and failures are retried up to three times. Players who list each other as recent Leetify teammates are shown as a party.
- **Page.** It keeps one connection to `/events` and redraws whenever the state changes. `/api/state` returns the same JSON.

If Steam changes those interfaces, `cs-stalker-live.exe -probe` prints the raw list or the error.

## Environment

| Variable | Purpose |
| --- | --- |
| `STEAMAPIKEY` | Required. Steam Web API key, from https://steamcommunity.com/dev/apikey |
| `LEETIFY_API_KEY` | Optional. Key for Leetify's public API (from https://leetify.com/app/developer); lookups work without one |
| `DATABASE_URL` | Optional. Postgres connection string, e.g. `postgres://user:pass@host/db?sslmode=require` |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` | Optional. Postgres connection in parts (all or none), used when `DATABASE_URL` is unset |
| `PORT` | Optional. Port to listen on, default 8085 |
| `SITE_PASSWORD` | Optional. When set, the browser asks for this password before showing anything (any user name works); `/healthz` stays open |

Variables already set in the environment take precedence over `.env`, and the file is optional.

## Deploying

`render.yaml` describes a free [Render](https://render.com) web service in Frankfurt, built with Go from `main` and redeployed on every push.

1. Open https://render.com/deploy?repo=https://github.com/shakerrdev/cs-stalker and sign in with GitHub.
2. Enter your `STEAMAPIKEY` when asked and apply the blueprint.

The service runs without a database. To add one, create a free Postgres project on [Neon](https://neon.com), copy its connection string and add it as `DATABASE_URL` in the service's Environment settings; the tables are created on the next start. `LEETIFY_API_KEY` can be added there too, and `SITE_PASSWORD` to keep the site to yourself.

Free Render services go to sleep after a while without visits, so the first request after a break takes noticeably longer.

## Tests

```sh
go test ./...
```

The database tests are skipped unless `TEST_DATABASE_URL` points at a Postgres database. They run inside a transaction that is rolled back:

```sh
TEST_DATABASE_URL="host=localhost user=postgres dbname=cs_stalker_test sslmode=disable" go test ./internal/db
```
