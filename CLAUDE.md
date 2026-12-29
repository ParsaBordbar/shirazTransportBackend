# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

A Go REST API serving a city's public-transport data: metro lines, stations, schedules, fares and trip planning, city bus routes and stops, intercity passenger terminals, mainline railway stations, GeoJSON, GTFS and OpenStreetMap data. It began as the Shiraz (Iran) metro API (the git remote is still `shirazMetroBackend`, the directory and Go module still say shiraz) and now serves any city with a data pack: one process serves one city, chosen by `CITY`, defaulting to Shiraz. See `ADDING_A_CITY.md`. The active code lives in `shiraz-transport-api/` (formerly `v2/`); `v1/` is an older iteration. All commands below assume you are working inside `shiraz-transport-api/`.

## Commands

```bash
# Run the server (the JSON datasets are embedded, so any working directory works)
cd shiraz-transport-api && go run ./cmd/main.go

# Build
cd shiraz-transport-api && go build ./cmd/main.go

# Run all tests
cd shiraz-transport-api && go test ./...

# Run a single package's tests
cd shiraz-transport-api && go test ./internal/services/...

# After adding/upgrading a dependency (vendor/ is committed)
cd shiraz-transport-api && go mod tidy && go mod vendor

# Regenerate Swagger docs (requires swag CLI)
cd shiraz-transport-api && swag init -g cmd/main.go
```

## Environment

Configuration comes from a `.env` file in `shiraz-transport-api/` or from real environment variables:

| Variable        | Required | Default | Description |
|-----------------|----------|---------|-------------|
| `OSM_URL`       | Yes      | —       | Base URL for Nominatim API (e.g. `https://nominatim.openstreetmap.org`) |
| `CITY`          | No       | `shiraz` | City pack to serve: a directory under `internal/configs/cities/`. An unknown name stops startup. |
| `PORT`          | No       | `8080`  | Listening port |
| `PUBLIC_HOST`   | No       | request `Host` | Host Swagger "Try it out" targets. Set on a platform that terminates TLS upstream. |
| `RATE_LIMIT`    | No       | `120`   | Requests per minute per client IP. `0` disables the limiter. |
| `CORS_ORIGINS`  | No       | `*`     | Comma-separated allowed origins. localhost (any port, incl. `127.0.0.1`, `[::1]`, `*.localhost`) is allowed on top of whatever is listed, so pinning this to a production domain never breaks local UI development. |
| `RATE_LIMIT_HEAVY` | No    | `RATE_LIMIT`/4 | Tighter per-IP budget for the CPU/upstream-bound endpoints (`/trip`, `/stations/search`, `/stations/nearby`, `/bus/trip`, `/bus/stops/search`, `/bus/stops/nearby`, `/terminals/search`, `/terminals/nearby`, `/rail/stations/search`, `/rail/stations/nearby`, `*/geojson`, `/osm/*`, `/schedules/calculate`, `/swagger`). `0` disables it. |
| `MAX_CONCURRENT` | No     | `256`   | Ceiling on requests in flight process-wide; excess is rejected with `503` rather than queued. `0` disables it. |
| `MAX_QUERY_BYTES` | No    | `1024`  | Longest accepted query string; longer gets `414` before any handler parses it. `0` disables it. |
| `TRUSTED_PROXIES` | No    | —       | Comma-separated IPs/CIDRs whose `X-Forwarded-For` may be believed; `*` trusts any peer. **Unset means the header is ignored** and rate limiting keys on the socket peer. See below. |
| `CALANDER_API`  | No       | —       | Base URL of the Iranian public-holiday calendar (pipe2time.ir). Only read for a `jalali` city. Unset means every day runs the weekday timetable. Spelling matches the deployed `.env`. |
| `REDIS_URL`     | No       | —       | Switches on route history (`redis://[:password@]host:6379/0`). Unset means the feature is off and the API is fully stateless. Redis is the only thing the process ever writes to. |
| `HISTORY_SECRET` | No      | auto    | HMAC key for history tokens. Unset means one is generated on first start and kept in Redis under the city's prefix (`hist:secret` for Shiraz), so tokens survive restarts and redeploys. Set it only when several instances share a Redis they do not all initialise. |
| `HISTORY_MAX_ENTRIES` | No | `50`   | Trips kept per token, newest first. |
| `HISTORY_TTL_DAYS` | No    | `90`    | Days a token's history survives without a read or write. Every access resets the clock. |

The server fails to start if `OSM_URL` is not set.

`TRUSTED_PROXIES` is the one setting that is wrong by default in both directions, so it has to match the deployment:

- **Behind a proxy** (Render, Fly, any platform terminating TLS upstream) — set it. The socket peer is the proxy, so leaving it unset collapses every client onto one rate-limit bucket and they throttle each other. Render's proxy pool has no stable address to enumerate, so `render.yaml` sets `*`, which is safe precisely because the container is not directly reachable.
- **Directly exposed** — leave it unset. `X-Forwarded-For` is then ignored. Trusting it here would let one attacker present a fresh client IP on every request and walk straight past the limiter.

The decision lives in `fiber.Config` (`ProxyHeader` + `EnableTrustedProxyCheck` + `TrustedProxies`, built by `fiberConfig()` in `cmd/main.go`); the limiter's key generator just calls `c.IP()` and inherits it.

## Architecture

### Startup sequence (`shiraz-transport-api/cmd/main.go`)
1. `configs.LoadEnv()` — env/`.env`, fails fast on missing `OSM_URL`.
2. `configs.LoadAll()` — loads the `CITY` pack into the `configs.*` globals, refusing a malformed one. The globals only change once the whole pack is good.
3. `store.Build()` — builds the immutable indexes and the weighted station graph, and **validates dataset invariants**. A bad dataset aborts startup instead of producing a silently unroutable network.
4. `services.StartNominatimCache()` — non-blocking; the listener binds immediately and the cache warms in the background.
4b. `services.StartHistory()` — no-op without `REDIS_URL`. With it, connects and resolves the signing secret in a background goroutine; only a malformed URL fails startup. Until Redis answers, the history routes return `503` and `/health` reports `"history":"connecting"`.
5. Middleware → `/` banner → `/swagger/*` → `routes.Register` → JSON 404 fallback.
6. Listen in a goroutine, then block on SIGTERM/SIGINT for a 10s graceful drain.

### Data layer (no database)
All data is static JSON in one pack per city, under `shiraz-transport-api/internal/configs/cities/<id>/`, compiled into the binary with `//go:embed cities`. `ADDING_A_CITY.md` documents the format.

- `city.json` → `configs.City` — settings code would otherwise hard-code: timezone (`City.Location()`, resolved once), language, `calendar` (`jalali`/`gregorian`), `bounds` (the sanity box) and `osm_bounds` (the upstream query area), `transfer_minutes`, `default_segment_minutes`, `redis_prefix`. Unknown fields are refused, because a misspelt optional setting would silently take its default.
- `lines.json` → `configs.MetroLines` — each line's optional `segment_minutes` prices its hops.
- `stations/<lineID>.json` → `configs.StationLists()` — required for every line. Lines 3 and 4 of Shiraz are `under_construction`: their stations are indexed and searchable but carry no graph edges (see below). A station can also carry its own `status` on an open line, as six Line 2 stations do.
- `schedules/<lineID>.json` → `configs.ScheduleFor(lineID)` — optional; a line without one publishes no timetable. `TimetabledLines()` lists those that do.
- `fares.json` → `configs.MetroFares` — optional. `price` is in `currency`; Iranian packs write `price_irr`/`price_toman` and `price` is derived.
- `network.json` → `configs.MetroNetworkInfo`, its `timezone` injected from `city.json`.
- `busStops.json` → `configs.BusStops` — optional, like the other bus files. One record per physical bus stop (`BS-nnn`), spelling variants as `aliases`, a hand-verified `metro_station_id` where the stop stands at a metro station. `lat`/`lon` come from OpenStreetMap for ~60% of stops; `coord_match` is `name` (an OSM stop of the same name on the route, `osm_node_id` set) or `order` (placed by position between two named matches, approximate). A stop without them is unlocated and absent from nearby/GeoJSON.
- `busRoutes.json` → `configs.BusRoutes` — routes as ordered `stop_id` references, each under the spelling that route's published listing used. `source` is `operator` (66 routes from the published table) or `osm` (9 routes known only from OpenStreetMap). No timetables exist upstream.
- `busGeometry.json` → `configs.BusGeometry` — one polyline per route direction from the OSM `route=bus` relations (Douglas-Peucker simplified, `[lon, lat]`). All three bus files are regenerated by `tools/osm_bus_match.py` from an Overpass download: it aligns each operator stop sequence to the OSM relation's platforms (weighted monotonic name matching, then proportional fill) and rejects any placement more than 150 m off the route polyline.
- `terminals.json` → `configs.Terminals` — optional intercity passenger terminals (`TM-01` مدرس, `TM-02` کاراندیش in Shiraz). Each record has a name, English name, rider aliases, coordinates from an OSM `amenity=bus_station` feature (`osm_type`/`osm_id`) and optional `bus_stop_ids` linking to city bus stops; the terminal serves those stops' routes as `bus_routes`. Empty lists when the pack has none.
- `railStations.json` → `configs.RailStations` — optional mainline passenger railway stations (`RS-01` ایستگاه راه‌آهن شیراز in Shiraz), separate from metro and light-rail stations in `stations/<line>.json`. Each record has a name, English name, rider aliases, coordinates from an OSM `railway=station` feature (`osm_type`/`osm_id`), optional `wikidata`/`wikipedia` references, optional `metro_station_id` linking to a metro station in the pack, and optional `bus_stop_ids` linking to city bus stops; the station serves those stops' routes as `bus_routes`. Empty lists when the pack has none.

To add a station or change data, edit the JSON — no migration. Because the files are embedded, a data change requires a rebuild, not just a restart.

### `internal/store` — the index layer
Built once at startup, read-only afterwards, so handlers never rescan slices:

- `StationByID` — O(1) lookup
- `AllStations` / `StationsOnLine` / `OpenStationsOnLine` / `Interchanges` — shared immutable slices (**never `append` to these**; copy first). `OpenStationsOnLine` is the stops a train makes; its ends are the termini in service, which is what directions, next-train boards, stats and the GTFS feed use
- `IndexOnLine`, `LineByID`, `FareByID`, `PartnersOf`
- `Neighbors(id) []Edge` — the weighted graph: `EdgeRide` edges between consecutive operational stations (a closed station mid-line is ridden through), `EdgeTransfer` edges (`TransferMinutes()`, from `city.json`) between interchange pairs
- `TravelMinutes(lineID, startIdx, destIdx)` — the single source of truth for segment durations, shared by the trip planner and the timetable calculator; a subtraction over cumulative minutes built from `segment_minutes`. In Shiraz, Line 1 hops are measured values from v1; Line 2 hops are fitted to the published poster (قهرمانان 06:00 → شهدای عادل‌آباد 06:03 → بسیج 06:08 → امام حسین 06:12, and 06:20 → 06:24 → 06:29 back), with only the split across دولت/رحمت interpolated
- `BusRoutes` / `BusRouteByID` / `BusStops` / `BusStopKeys` / `BusStopByID` / `BusStopByName` / `BusRouteStopIDs` / `BusShapes` / `BusStopsAtMetro` / `BusRoutesAtMetro` — the bus index (`store/bus.go`). Every spelling of a stop is folded by `BusStopKey` (`busStopFixes` collapses بولوار/بلوار, چهار راه/چهارراه, the (ع) honorific and recurring typos on top of `utils.FoldPersian`, then strips spaces) and mapped to the stop's ID, so a rider's input finds the stop however it is written. Bus inputs are always bus stops; metro station IDs are outputs only.
- `Terminals` / `TerminalByID` / `TerminalByName` / `TerminalKeys` — the terminal index (`store/terminals.go`), built after the bus index so `bus_stop_ids` resolve and inherit their routes. Spellings fold through `TerminalKey` (`utils.FoldPersian` then strip spaces), covering the ID, name, English name and aliases.
- `RailwayStations` / `RailwayStationByID` / `RailwayStationByName` / `RailwayStationKeys` — the railway station index (`store/railway.go`), built after the bus and metro indexes so `metro_station_id` and `bus_stop_ids` resolve and inherited bus routes are computed. Spellings fold through `RailwayStationKey` (`utils.FoldPersian` then strip spaces), covering the ID, name, English name and aliases.
- `Generation()` — a counter bumped at the end of each successful `Build()`. Everything the store exposes is immutable between generations, which is what lets `services` cache values derived from it and know when to recompute

`configs.LoadFS` rejects a malformed pack: a bad `city.json`, a line with no station file, a station or schedule file no line claims, a timetable with no headway, a bad time, or a last train before its first (service past midnight is not supported, and would otherwise come out as an empty timetable).

`Build()` rejects: empty or duplicate station IDs, a `line_id` that disagrees with the file it came from, non-contiguous `order` values, interchange references that cannot be resolved, a `segment_minutes` of the wrong length or with a non-positive hop, a `station_count` that disagrees with the station file, and a timetable naming a station that is not on its line or not open. For buses it rejects a duplicate stop or route ID, two stops whose spellings fold to the same key, a route with fewer than two stops or non-contiguous orders, a call referencing an unknown `stop_id` or a spelling that stop does not answer to, a `metro_station_id` naming an unknown station, a stop with one coordinate but not the other or coordinates outside the city's `bounds` or without a `coord_match`, a route whose `source` is neither `operator` nor `osm`, and a shape naming an unknown route, an unknown direction, or a second shape for the same direction. For terminals it rejects an empty or duplicate ID, an empty name, missing/one-sided or out-of-bounds coordinates, unpaired or unknown `osm_type`/`osm_id`, an unknown or duplicated `bus_stop_id`, and two terminals whose spellings fold to the same key. For railway stations it enforces the same ID, name, coordinate, bounds, OSM pair, bus-stop and folding-collision rules, plus a `metro_station_id` that does not name a station in the pack.

### Request flow
```
fiber router (routes/routes.go)
  → middleware (recover → requestid → logger → cors → concurrency guard →
                request guard → rate limit → heavy rate limit →
                compress → cache-control → etag)
    → handlers/ (validate params, call a service)
      → services/ (business logic, external API calls)
        → store.* (indexed station/line/fare data)
```

Ordering carries the load-shedding logic: everything that can reject a request runs **before** anything that spends work on it, so a flood costs a map lookup instead of a compressed, ETagged response body. `logger` sits near the top so throttled and shed requests still appear in the log — during an attack those are the interesting ones — and `cors` precedes the rejections so a `429`/`503` is readable from a browser instead of surfacing as an opaque CORS failure.

### Abuse controls (`internal/middleware/guard.go`)
The per-IP limiter alone is not sufficient, so three other controls sit alongside it:

- **Concurrency guard** — a process-wide in-flight ceiling (`MAX_CONCURRENT`). It rejects rather than queues: queued requests still hold connections and buffers, so under a flood the footprint grows until the container is OOM-killed. Bounding the working set keeps accepted requests fast.
- **Heavy-path budget** — `/health` is a map lookup, `/trip` runs Dijkstra and `/geojson` serialises the network. Billing both against one budget makes the cheap ceiling the expensive ceiling, so `isHeavyPath` routes the costly endpoints to a second, tighter limiter.
- **Request guard** — the API is read-only apart from `/history`, so anywhere else anything that is not `GET`/`HEAD`/`OPTIONS` gets `405`, and an oversized query string gets `414`, both before a handler parses anything. `isWritablePath` admits `POST`/`DELETE` on exactly the `/api/v2/history` subtree (a path that merely starts with those letters does not count). CORS advertises `POST,DELETE` for the same reason, or a browser preflight for a history write would fail.

Both limiters use a **sliding** window, not Fiber's default fixed one: a fixed window resets on a wall-clock boundary, so a client that spends its budget just before the reset and again just after pushes 2× the nominal rate through in an instant.

### Fiber strings are not yours to keep
Strings from `c.Query`, `c.Params`, `c.IP` and friends alias a request buffer that is reused for the connection's next request (`Immutable` is off). Using one during the request is fine; retaining one is not. Anything that outlives the request must `strings.Clone` first: `keyedMemo` clones its key before storing it or passing it to `build`, because the built value is cached too and usually embeds the key, and `clientIP` clones because the limiter keeps it as a map key. It only shows up across concurrent keep-alive connections: before the fix 47% of `/geojson?line=` answers were wrong under load while every sequential test passed. `TestCachedAnswersSurviveConcurrentConnections` and `TestForwardedClientKeepsItsBudgetAcrossProxyConnections` drive a real listener for this reason.

### Caching derived answers (`internal/services/memo.go`)
`/stats`, `/geojson`, `/stations/geojson`, the per-line GeoJSON, `/trip` and the search corpus are all pure functions of the embedded datasets, yet each was recomputed per request. `memo[T]` and `keyedMemo[T]` cache them against `store.Generation()`, so they are computed once and recomputed only after a rebuild.

Two rules make this safe, and both are load-bearing:

- **Cached values are shared — treat them as read-only**, the same contract `store.AllStations()` already carries. Handlers only marshal them.
- **Only closed key spaces may be cached.** `PlanTrip` resolves both station IDs against the store *before* forming a cache key, bounding it at stations². Caching ahead of that check would let the query string mint unbounded keys and turn the cache into a memory leak — the same class of bug as the old rate-limiter key explosion.

Search additionally pre-folds its corpus at index time. Persian folding (a `Replacer` pass, `ToLower`, `Fields`, `Join`) previously ran over every field of every station on *every* query and dominated the endpoint's cost.

Measured on an M4 (`go test ./internal/services/ -bench . -benchmem`):

| Benchmark | Before | After |
|---|---|---|
| `SearchStations` | 141 µs, 86 KB, 2102 allocs | 4.1 µs, 336 B, 6 allocs |
| `PlanTrip` | 6.4 µs, 9.8 KB, 89 allocs | 45 ns, 16 B, 1 alloc |
| `NetworkStatistics` | 6.9 µs, 13.7 KB, 20 allocs | 14 ns, 0 allocs |
| `NetworkGeoJSON` | 8.3 µs, 28.5 KB, 344 allocs | 10 ns, 0 allocs |
| `StationsGeoJSON` | 7.4 µs, 25.9 KB, 318 allocs | 10 ns, 0 allocs |

These are exactly the endpoints the heavy rate limiter guards, so the win compounds: the costliest routes are now the cheapest to serve under load.

A cached value still costs a marshal per request, so the largest answers (the GeoJSON collections, `/bus/connections`, `/bus/stops`, `/bus/routes`, `/stations/all`, `/terminals`, `/terminals/geojson`, `/rail/stations`, `/rail/stations/geojson`) go through `services.Rendered`, which keeps the marshalled bytes per closed key. Handlers call `sendRendered`. For `/bus/geojson` that is 1.25 ms and 9624 allocations down to under 2 µs. Bus search pre-folds spellings at index time (`store.BusStopKeys`), and the bus planner searches dense `int32` states rather than hashing `(route, position)` pairs.

### Services
- **`refresh.go`** — `keepFresh`, the background loop behind the Nominatim and holiday caches: refresh, wait the interval, and on failure retry with exponential backoff capped at 6 hours rather than waiting a full interval.
- **`osm.service.go`** — Nominatim. `StartNominatimCache()` returns immediately and refreshes weekly through `keepFresh`. Every handler reads the cache, including the legacy `/stations` (`SlimCachedStations`), so no request ever reaches Nominatim.
- **`overpass.service.go`** — Overpass API with mirror fallback (three public mirrors in order), querying `City.OverpassBBox()`, with the response size bounded.
- **`overpass.cache.go`** — 24h TTL cache in front of Overpass. On a cold cache callers wait on the fetch lock, so a burst collapses into one upstream call. With a stale copy nobody waits: callers get it while one request refreshes. A failure is remembered for `overpassRetryAfter` (5 min), so an outage does not make each queued request retry the mirrors in turn.
- **`trip.service.go`** — **Dijkstra** (`container/heap`) over `store`'s weighted graph, minimising minutes, not hops. Returns per-line steps, ride vs transfer minutes, route distance, step-free accessibility and the cheapest covering fare. `TripOptions{Wheelchair}` is a *routing* input, not a label: `stepFreeEdge` blocks transfer edges at stations without step-free access, so an accessible route can change lines somewhere else instead. It deliberately does not block riding *through* an inaccessible station — the rider never leaves the train — which is also how the `step_free_accessible` flag is computed. The two records of an interchange are one physical station: a transfer edge out of the origin or into the destination costs nothing and is trimmed from the path (`trimInterchangeEnds`), and a trip between them is refused as the same station (`sameStation`). So `plan.origin` keeps the requested record while `steps[0].from` is where the rider boards. Every name in a plan ships in both languages: the English field keeps its original name (`origin_name`, `from_name`, `line_name`, `direction`) and a `_fa` sibling carries the Persian, so existing clients are unaffected.
- **`tripSchedule.service.go`** — places a finished plan on the clock: first train after the rider reaches each platform, the wait before it, and the arrival. `ScheduleTripOn` resolves the service day from the calendar unless `holiday=` forces one, the same as `/schedules`. The access walk is added to the clock itself, not to an `HH:MM` string, so a walk past midnight means the last train has gone rather than wrapping to the morning timetable. Uncached on purpose — a departure time is exactly the unbounded key space `memo.go` warns about (1440 × stations²), and the overlay is a few map lookups over an already-cached plan.
- **`journey.service.go`** — door-to-door. Resolves each coordinate to the nearest few stations, plans every pair, and keeps the lowest walk + ride + walk total, so it can board a station that is not the closest. For an end given as coordinates, the plan and the walking leg name the record the ride actually uses. Coordinates never reach a cache key: they are resolved to station IDs first, the same rule that keeps `PlanTrip` bounded.
- **`gtfs.service.go`** — the network as a GTFS static feed (zip), cached as a single entry keyed on `store.Generation()`, `CalendarGeneration()` (`calendar_dates.txt` is built from the holiday cache) and today's date (the validity window starts today). Stop times past midnight count on from `24:00`, as the spec requires. Stop times come from `store.TravelMinutes`, so the feed and `/trip` cannot disagree about a ride. Only operational lines are exported: a feed asserts that service runs. A line closed on a service day (Line 2 on holidays) simply gets no trips under that `service_id`. Because Fridays are ordinary days, weekday service runs all seven days in `calendar.txt` and each holiday appears in `calendar_dates.txt` as a **pair** of exceptions — removed from weekday, added to holiday — or a consumer would run both timetables on the same date.
- **`schedule.service.go`** — `CalculateSchedule` (timetable between two stations on one line) and `NextTrains`. Times are in `City.Location()`; the tz database is embedded through `time/tzdata`, so no host setup is needed. The `*On` variants take a `*bool` holiday override: **nil means "ask the calendar"**, which is what moved the holiday decision off the client. Every timetable read goes through `lineTimetable(lineID, forward, holiday)`, which returns the per-station table **and the line's headway**: Line 1 runs every 5 minutes with a reduced holiday table, Line 2 every 40 minutes with **empty holiday tables, because it does not run on public holidays**. That distinction is typed: `errNoTimetable` (the line publishes nothing) versus `errLineClosed` (published, but not today), and a closed line is an *answer* — an empty schedule with a `note` — not a 400. The lookup is scoped to the station's own line because the tables are keyed by station *name* and the interchange carries the same name on both lines; `ServiceDay.closed_lines` lists the lines shut on a given day while `closed` stays network-wide.
- **`calendar.service.go`** — Iranian public-holiday calendar, for a `jalali` city only, cached ~6 months through `keepFresh`; a refresh where any year failed keeps what was known for it and retries. A `gregorian` city has no holiday source, its Jalali fields are omitted and `/calendar/month` and `/calendar/year` answer 404. Holidays are sorted once at refresh, since `/calendar/today` and the GTFS feed ask on every call. Two upstream traps are handled: `/api/:year/events.json` covers Farvardin only (the full year is `/api/:year/index.json`), and the cache holds three Jalali years because a Jalali year runs March to March, so "this year" alone leaves a gap either side of Nowruz. Holidays are indexed by the event's own Gregorian `mDate`, so a lookup never depends on a conversion. **Fridays are ordinary service days** — only dates the calendar marks switch the timetable. A cold or unconfigured cache answers "weekday", which is the safe failure: it never tells a rider a train is not running when it is.
- **`search.service.go`** — ranked bilingual search with Persian/Arabic character folding (ی/ي, ک/ك, diacritics, ZWNJ). The folding itself is `utils.FoldPersian`, shared with the bus stop index.
- **`bus.service.go`** — the bus network. `ResolveBusStop` turns input into one stop: an ID, an exact spelling, or a partial that matches exactly one stop; an ambiguous name is a typed error carrying candidates, which the handler turns into a 400 rather than a guess. `PlanBusTrip` is Dijkstra over (route, position) states: riding to the adjacent stop costs 1, changing route at the same stop costs `busTransferCost` (1000), so the answer has the fewest changes first and the fewest stops second — the only defensible ordering when no timetable exists to count minutes. Routes are assumed bidirectional. The trip is not cached — both ends resolve to stop IDs first and the search is a few thousand heap operations — but the stop→positions index is memoized on `store.Generation()`. `BusAtMetroStation` is the one metro→bus bridge, served under `/stations/:id/bus` and `/bus/connections`: the hand-verified `metro_station_id` stops first (`link: verified`), then every located stop within 400 m of the station nearest first (`link: nearby`, with distance and walking minutes), routes as the union. Only 18 stops carry the hand link, so without the proximity pass half the stations answered empty. Memoized per station ID on `store.Generation()`. Trip legs carry a straight-line `distance_km` only when every stop on the leg is located, so a partial figure never reads as the whole.
- **`bus.geo.service.go`** — `NearbyBusStops` (haversine over located stops only) and `BusGeoJSON(routeID)`, a `keyedMemo` keyed by route ID or `""` for the network; the handler resolves the route first so the key space is the route set. LineStrings are the OSM shapes per direction, Points the located stops.
- **`terminals.service.go`** / **`terminals.geo.service.go`** — `SearchTerminals` ranks terminal names, English names and aliases with `store.TerminalKey` (exact > prefix > substring, empty query lists all), `NearbyTerminals` reuses `nearest`/`walkMinutes`/compass like stations and bus stops, and `TerminalsGeoJSON` is cached per `store.Generation()` as styled Points with `bus_stop_ids`, `bus_routes` and the OSM reference.
- **`railway.service.go`** / **`railway.geo.service.go`** — `SearchRailwayStations` ranks mainline railway station IDs, names, English names and aliases with `store.RailwayStationKey` (exact > prefix > substring, empty query lists all), `NearbyRailwayStations` reuses the shared distance/walking/bearing helpers, and `RailwayStationsGeoJSON` is cached per `store.Generation()` as styled Points carrying `kind: railway_station`, `metro_station_id`, `bus_stop_ids`, `bus_routes`, OSM and encyclopedia references.
- **`history.service.go`** — route history, the one stateful feature; off unless `REDIS_URL` is set. There are no accounts: `POST /history/token` mints 16 random bytes plus a 16-byte truncated HMAC-SHA256 tag under the server secret, hex, joined with a dot. **Minting stores nothing** — the tag is what lets the server later tell its own token from a typed string, so a Redis key is created only when a *verified* token first writes. That is what keeps the key space closed (the same rule as `memo.go`): a request presenting a made-up token never allocates. Per token Redis holds one LIST `<prefix><id>` of compact entries (`City.RedisPrefix`, which is `hist:` for Shiraz and `hist:<city>:` by default, so cities can share a Redis) (`{m,o,d,w,t}`), newest first, `LTRIM`med to `HISTORY_MAX_ENTRIES` and `EXPIRE`d after `HISTORY_TTL_DAYS`; every read or write resets the expiry. Re-recording the newest route `LSET`s its timestamp instead of stacking a duplicate. Entries are validated against the store before anything is written: metro ends must be station IDs, bus ends go through `ResolveBusStop` (an ambiguous name is a 400 with candidates) and only the ID is stored — names are resolved from the current dataset on read, so a renamed station never leaves a stale name behind. Nothing else is stored: no IP, no user agent, no coordinates. `/history/frequent` is computed over the list on each call, at most `HISTORY_MAX_ENTRIES` items. The secret is `SET NX`'d on first start, so two instances racing on one Redis converge on the same key. Every Redis call carries a 2-second timeout, and every history response is `Cache-Control: private, no-store` — the cache-control middleware leaves a handler-set header alone precisely so this survives. `/history` is billed against the heavy rate limit.
- **`geo.service.go`** — haversine `NearbyStations`, plus GeoJSON `FeatureCollection` output with simplestyle-spec colours.
- **`network.service.go`** — neighbour lookup and network-wide statistics.

### Jalali dates (`utils/jalali.util.go`)
Conversion uses the breaks-table algorithm, not the naive 33-year cycle: the Jalali leap pattern shifts at documented break years, and the cycle arithmetic drifts by a day around some new years. It is verified against every `jDate`/`mDate` pair the calendar API publishes (220 for one year, zero mismatches) plus a full round trip over 1400–1410. Only the month-grid rendering needs it; holiday lookups key on the upstream's Gregorian date directly.

### Fare products
`fares.json` prices several kinds of product. `trips` (a fixed number of journeys) and `period` (valid for a span of time) both mean the price is **not** the cost of one ride, and `requires_id` means it is not available to every rider. `isSingleJourneyFare` is the one predicate that decides this, shared by the trip planner's "cheapest covering fare" and the GTFS `fare_attributes` table — without it a monthly pass gets quoted as the price of a single journey.

### Line status
`lines.json` gives every line a `status`; a station inherits it unless its record says otherwise. Only `operational` stations enter the routing graph, `OperationalStations()`, `Interchanges()`, nearby search, coordinate journeys and the GTFS feed. Stations of a line under construction are still served by `/lines/:id`, `/lines/:id/stations`, `/stations/:id`, `/stations/all` and `/stations/search`, each carrying `status: under_construction`; `/trip`, `/schedules/calculate` and `/schedules/next` refuse them with "not open yet". A station under construction in the middle of an open line is ridden through, not a dead end: ride edges join consecutive *operational* stations, and `TravelMinutes` still counts the hops across the closed one. Its timetable must not list it, or `Build()` refuses the pack. An unopened station may lack coordinates (`lat`/`lon` omitted), so GeoJSON emits only located points and a LineString only when two or more are located. An unopened interchange (L3-01 at میرزای شیرازی, L4-01 at رازی) declares its open partner one-way: the unopened line advertises the connection, the open line does not. `Build()` also rejects an operational station without coordinates and any located station outside the Shiraz bounding box.

### Terminal records
`terminals.json` holds the intercity terminals as `TM-01` (پایانه مدرس, Modarres) and `TM-02` (پایانه کاراندیش, Karandish). Coordinates come from the corresponding OpenStreetMap `amenity=bus_station` ways (`way/977938657` and `way/1210924035`), recorded as `osm_type`/`osm_id` so a later edit can be re-checked. The bus-stop table spells کاراندیش as `BS-089` (routes 17, 72 and 77), so that terminal links to it; no published stop is named for Modarres. Terminal endpoints mirror the bus stop set: list, search, nearby, detail and GeoJSON.

### Railway station records
`railStations.json` holds the city's mainline passenger railway stations; in Shiraz that is `RS-01` (ایستگاه راه‌آهن شیراز, Shiraz Railway Station). Its coordinates come from the OpenStreetMap `railway=station` node `828648487`, with `wikidata=Q5951511` and `wikipedia=fa:ایستگاه راه‌آهن شیراز` recorded for provenance. `metro_station_id` links it to the planned Line 3 metro station راه‌آهن (`L3-08`, under construction); no city bus stop is verified at the station yet, so `bus_stop_ids` and `bus_routes` are empty. Railway endpoints mirror the terminals set: list, search, nearby, detail and GeoJSON under `/rail/stations`, and mainline stations are not part of the metro routing graph or GTFS feed.

### Station ID format
Station IDs follow the pattern `L1-01` (line 1), `L2-05` (line 2), `L3-08` (line 3) and `L4-08` (line 4). Line 2 has ten records in fa.wikipedia order: شکوفه (L2-07), قهرمانان (L2-01), شهدای عادل‌آباد (L2-02), دولت (L2-03), رحمت (L2-04), بسیج (L2-05), ۱۵ خرداد (L2-08), امام حسین (L2-06), آزادی (L2-09), اطلسی (L2-10). IDs stay stable when stations are inserted, because history stores them, so ID order is not line order. Only قهرمانان, شهدای عادل‌آباد, بسیج and امام حسین are open, matching the four stops on the operator's poster; the rest are `under_construction`. The four new stations' coordinates are OSM construction/proposed nodes, and their hops are placeholders at `default_segment_minutes` except بسیج → ۱۵ خرداد → امام حسین, which splits the measured 4 minutes 2 + 2. استقلال, listed open since 2026 by en.wikipedia, is not in the dataset yet; nor are سعدیه and حافظیه past اطلسی. Coordinates are the matching OpenStreetMap station node, recorded per station in `osm_node_id` so a later edit can be re-checked against the source instead of re-guessed. Interchange stations declare each other via `interchange_with`, which accepts either a station ID or a line ID; `store` resolves a line ID to the geographically nearest reciprocal interchange and records the edge in both directions.

### API surface (`/api/v2`)

| Route | Description |
|-------|-------------|
| `GET /health` | Liveness + dataset/cache readiness |
| `GET /info` | Network-wide metadata |
| `GET /stats` | Counts, per-line stats, bounding box |
| `GET /lines` | All lines |
| `GET /lines/:lineId` | Single line (`line1` … `line4`) |
| `GET /lines/:lineId/stations` | Ordered station list |
| `GET /lines/:lineId/schedule` | Schedule (weekday/holiday, forward/backward) |
| `GET /lines/:lineId/geojson` | Line as a GeoJSON FeatureCollection |
| `GET /stations/all` | All stations; optional `?line=&interchange=&wheelchair=` filters |
| `GET /stations/search?q=` | Ranked bilingual search (`?line=`, `?limit=`) |
| `GET /stations/nearby?lat=&lon=` | Nearest stations (`?radius=` metres, `?limit=`) |
| `GET /stations/geojson` | All stations as GeoJSON |
| `GET /stations/osm` | Cached Nominatim station data |
| `GET /stations/osm/status` | Cache metadata (count, age) |
| `GET /stations/:stationId` | Single station detail |
| `GET /stations/:stationId/neighbors` | Adjacent stations and transfer edges |
| `GET /stations/:stationId/bus` | Bus stops serving a metro station (verified links, then located stops within 400 m) and the routes calling there |
| `GET /interchanges` | All interchange stations |
| `GET /fares` | Fare types and prices |
| `GET /fares/:fareId` | Single fare |
| `GET /trip` | Trip plan. Ends given as station IDs (`origin`/`dest`) or coordinates (`from_lat`/`from_lon`, `to_lat`/`to_lon`), mixable. `wheelchair=true` routes step-free; `depart_at=HH:MM` adds boarding/arrival times and the wait (`date=`, `holiday=` as for schedules) |
| `GET /schedules` | Full schedule dump |
| `GET /bus/routes` | All city bus routes (number, ends, stop count). `?stop=BS-042` or `?stop=<name>` — only routes calling at that bus stop |
| `GET /bus/routes/:routeId` | One bus route with its ordered stop list; each call carries a `stop_id` |
| `GET /bus/stops` | Every bus stop with the routes serving it (`?limit=`) |
| `GET /bus/stops/search?q=` | Ranked stop search, Persian folding (`?limit=`) |
| `GET /bus/stops/nearby?lat=&lon=` | Nearest located bus stops (`?radius=` metres, `?limit=`) |
| `GET /bus/stops/:stopId` | One bus stop (`BS-042`): aliases, routes, coordinates, metro station if it stands at one |
| `GET /bus/geojson` | Bus network as GeoJSON (OSM polylines per direction + located stops) |
| `GET /bus/routes/:routeId/geojson` | One bus route's polylines and stops as GeoJSON |
| `GET /bus/connections` | Every metro station with the bus stops and routes at it |
| `GET /bus/trip?from=&to=` | Bus itinerary between two bus stops (ID or name): fewest changes, then fewest stops |
| `GET /terminals` | Every intercity passenger terminal with aliases, OSM source, bus stops and bus routes (`?limit=`) |
| `GET /terminals/search?q=` | Ranked terminal search, Persian folding (`?limit=`) |
| `GET /terminals/nearby?lat=&lon=` | Nearest terminals (`?radius=` metres, `?limit=`) |
| `GET /terminals/geojson` | Terminals as GeoJSON points |
| `GET /terminals/:terminalId` | One terminal (`TM-01`, `TM-02`) with its bus routes |
| `GET /rail/stations` | Every mainline railway station with aliases, OSM source, metro link, bus stops and bus routes (`?limit=`) |
| `GET /rail/stations/search?q=` | Ranked railway station search, Persian folding (`?limit=`) |
| `GET /rail/stations/nearby?lat=&lon=` | Nearest railway stations (`?radius=` metres, `?limit=`) |
| `GET /rail/stations/geojson` | Railway stations as GeoJSON points |
| `GET /rail/stations/:stationId` | One railway station (`RS-01`) with its metro station link and bus routes |
| `POST /history/token` | Mint an anonymous history token (no account; stores nothing until first write). Requires `REDIS_URL` |
| `GET /history` | The token's trips, newest first (`?limit=`). Token in `X-History-Token` or `Authorization: Bearer` |
| `POST /history` | Record a trip: `{mode: metro\|bus, origin, dest, wheelchair?}`; bus ends may be names, only IDs are stored |
| `GET /history/frequent` | Distinct routes ranked by times recorded, then recency (`?limit=`, default 5) |
| `DELETE /history` | Forget everything stored for the token; the token stays valid |
| `GET /schedules/calculate` | Timetable between two stations (`?date=`, `?holiday=` forces) |
| `GET /schedules/next` | Next departures from a station (`?date=`, `?holiday=` forces) |
| `GET /calendar/month` | One Jalali month, ready to render (`?year=&month=`, defaults to now) |
| `GET /calendar/year` | All twelve months of a Jalali year |
| `GET /calendar/holidays` | Cached public holidays (`?year=` Jalali) |
| `GET /calendar/service` | Which timetable runs on a date, and why (`?date=`) |
| `GET /calendar/status` | Holiday cache metadata |
| `GET /geojson` | Whole network as GeoJSON |
| `GET /gtfs.zip` | Whole network as a GTFS static feed |
| `GET /osm/overpass/{stations,lines,entrances,amenities}` | Cached Overpass data |
| `GET /stations` | **Legacy** slim view of the cached Nominatim data |
| `GET /swagger/*` | Swagger UI |

Route ordering in `routes.go` matters: every literal `/stations/...` path must be registered **before** `/stations/:stationId`, `/bus/stops/search` and `/bus/stops/nearby` before `/bus/stops/:stopId`, `/terminals/search`, `/terminals/nearby` and `/terminals/geojson` before `/terminals/:terminalId`, and `/rail/stations/search`, `/rail/stations/nearby` and `/rail/stations/geojson` before `/rail/stations/:stationId`, or the wildcard swallows it.

### Errors
All handlers return `models.APIError{error, code, details}`. Helpers live in `handlers/common.handler.go`: `badRequest` (400), `notFound` (404), `unavailable` (503), `upstreamFailed` (502).

### Swagger
Docs are generated via `swaggo/swag` from godoc annotations on each handler; output lives in `shiraz-transport-api/docs/`. Re-run `swag init -g cmd/main.go` after adding or changing annotations. `docs.SwaggerInfo.Host` **and** `.Schemes` are set per request so "Try it out" works on whatever domain the API is deployed to — the scheme is pinned to the one the request arrived on (honouring `X-Forwarded-Proto`), because Swagger UI calls the first scheme in the list and advertising `http` first would make an HTTPS deployment fire blocked mixed-content requests.

All 62 registered routes carry a `@Router` annotation; a route without one is invisible in the UI even though it serves traffic.

## Deployment

The server deploys itself on `git pull`, and that is the only deploy path. `deploy/hooks/post-merge` (plus `post-rewrite` for `pull --rebase`) runs `deploy/server.sh deploy` after a pull on `main` that touches `shiraz-transport-api/` or `deploy/server.sh`, in a clone set up with `git config core.hooksPath deploy/hooks` and `git config deploy.target local`. Anywhere else (a laptop) the hook does nothing. The binary is the whole deployment — every dataset is `go:embed`ed — so a data change means a rebuild.

`server.sh` runs the app under `nohup` (and `setsid`, so closing the ssh session or a Ctrl-C during the pull cannot reach it) with no systemd and no sudo. Everything it owns lives in `run/` at the repo root (gitignored): the binary, `.prev` for rollback, `app.pid` and `app.log` (rotated once past 50 MB). Configuration is `shiraz-transport-api/.env`, which the app reads from its working directory, so `server.sh` starts it from there and takes the health URL's port from it. `deploy` is test → build → stop (SIGTERM, 15s for the 10s drain, then SIGKILL) → start → poll `/api/v2/health`; on failure it prints the log tail and restarts the previous binary. `start` refuses when something else already answers on the port, because that process would pass the health check while ours died on bind. Other verbs: `start`, `stop`, `restart`, `status`, `logs`. `nohup` does not survive a reboot or a crash; an `@reboot` crontab line covers the first.

The deploy runs `go test ./...` first on purpose: `store.Build()` aborts startup on a bad dataset, so an unvalidated station JSON would otherwise land as a dead process.

**`vendor/` is committed** so the server builds with no network: `server.sh` sets `GOFLAGS=-mod=vendor GOPROXY=off`, so a host that cannot reach `proxy.golang.org` fails fast instead of hanging at `go: downloading`. `GOPROXY=off` still lets an older `go` switch to a newer toolchain already in the module cache; it only stops a fetch. `/usr/local/go/bin` is put first in `PATH` so an official install beats a lagging distro package (the production box has Ubuntu's 1.22 in `/usr/bin`). After changing dependencies run `go mod vendor` and commit the result, or every build fails with "inconsistent vendoring". `shiraz-transport-api/.gitignore` ends with `!/vendor/**` because generic patterns (`logs/`, `dist/`) otherwise drop directories the build needs.

The tz database is embedded in the binary, so the host needs no `tzdata`. To deploy another city, set `CITY` in `.env` on its own host or port; nothing else in deployment changes.

## Tests

`go test ./...` covers:

- `internal/store` — validates the shipped datasets against every invariant `Build()` enforces, plus graph connectivity, bidirectional transfers, `TravelMinutes` symmetry and the Line 2 segment costs against the published timetable. **This is the test that fails when someone hand-edits the station JSON.**
- `internal/configs` — a pack with each kind of mistake is refused and leaves the loaded city untouched; optional files may be absent.
- `internal/citytest` — boots a synthetic city from `internal/configs/testdata/testville` (line IDs that are not `lineN`, a daylight-saving timezone, a Gregorian calendar, euros, no buses) through the real routes and fails if any response or GTFS file mentions another city's data, which is what catches new hard-coding. `TestEveryShippedCityBuilds` in `internal/store` validates every embedded pack, so a new city needs no test of its own to be checked.
- `internal/routes` — boots the real middleware stack and router in-process and asserts every offline route (both lines' schedules included) returns valid JSON `200`, that literal `/stations/...`, `/terminals/...` and `/rail/stations/...` paths still beat their `:id` wildcards, and that errors keep the `APIError` shape.
- `internal/services` — that every cached answer equals a fresh computation, that the caches invalidate when `store.Build()` advances the generation, that `PlanTrip` rejects unknown station IDs *before* they can become cache keys, and benchmarks for the hot paths. `schedule_test.go` pins the Line 2 timetable to the operator's poster (first/last train per direction, 40-minute headway, both directions at بسیج, empty-with-note on holidays, the two امام حسین records answering only for their own line). `planning_test.go` covers the newer planning modes: a wheelchair route refuses inaccessible ends and caches separately from the unconstrained one, a schedule counts the wait and refuses to invent a departure after the last train, a coordinate journey's parts sum to its door-to-door total, and the GTFS feed's IDs all resolve with monotonic stop times.
- `internal/services` (bus, `bus_test.go`) — each leg is a contiguous run of its route's stops and legs chain first-stop to last-stop, a direct route beats any transfer, itineraries are symmetric, ID / exact spelling / alias / Arabic-yeh input resolve to the same stop, a metro ID is *not* a bus stop, ambiguous names carry candidates, spelling variants fold to one stop, exact spellings rank first, the route filter agrees with the stop record, the positions memo follows the store generation, nearby stops come back nearest-first inside the radius and only when located, the bus GeoJSON is cached until the store rebuilds and a single route's collection is a subset of the network's, and a fully located leg reports a plausible straight-line distance.
- `internal/store` (bus) — every call resolves by ID and by its spelling to the same stop, every stop is served, metro links resolve in both directions, the published spelling variants fold to one key, located stops are consistent (both coordinates, inside Shiraz, a `coord_match`, an `osm_node_id` when matched by name) and more than half the stops are located, route calls carry their stop's coordinates, and every shape belongs to its route, has no jump over 2 km, and keeps the route's located stops within 400 m of it.
- `internal/store` / `internal/services` (terminals) — the terminal index resolves IDs, names, English names and aliases (including Arabic-yeh and spacing variants), every terminal is located inside the bounds with an OSM source, linked `bus_stop_ids` resolve and their routes appear in `bus_routes`, and `Build()` refuses broken terminal records (empty/duplicate ID, missing or out-of-bounds coordinates, bad OSM pair, unknown bus stop, colliding aliases). Search ranks exact/prefix/substring, nearby orders and bounds correctly, and the GeoJSON cache follows the store generation. `internal/citytest` checks a pack with no terminals answers empty lists.
- `internal/store` / `internal/services` (railway) — the railway index resolves IDs, names, English names and aliases (including Arabic-yeh, ZWNJ and spacing variants), every station is located inside the bounds with an OSM source, its `metro_station_id` resolves and any linked `bus_stop_ids` inherit their routes, and `Build()` refuses broken railway records (empty/duplicate ID, missing or out-of-bounds coordinates, bad OSM pair, unknown metro or bus stop, duplicated bus stop, colliding aliases). Search ranks exact/prefix/substring, nearby orders and bounds correctly, and the GeoJSON cache follows the store generation. `internal/citytest` checks a pack with no railway stations answers empty lists.
- `internal/services` (history, `history_test.go`) — against an in-process Redis (`miniredis`): everything is `ErrHistoryDisabled` without `REDIS_URL`; the secret is generated once, stored hex in Redis and reused across a restart so old tokens stay valid; minting creates no key; a token with a flipped tag, flipped ID, missing tag, wrong length or foreign signature is rejected for reads and writes; malformed entries (missing end, unknown station, same place, unknown mode, metro ID as a bus stop, ambiguous name) are refused before any key exists; listing is newest first with names resolved and honours `limit`; re-recording the newest route dedupes while the wheelchair variant does not, and the list trims to the cap; frequent ranks by count then recency; clear deletes the key but not the token; the TTL is set on write, refreshed on read and the key vanishes after idle expiry; tokens are unique.
- `internal/routes` (history) — boots `miniredis` in `TestMain` and drives the routes end to end: mint → record metro and bus → list → frequent → delete, with `private, no-store` on every answer; every route is `401` with `WWW-Authenticate` for a missing, garbage or forged token and accepts `Authorization: Bearer`; bad bodies map to `400`/`404`; two tokens cannot see each other; `POST` outside `/history` is still `405`; `/health` reports `"history":"ok"`.
- `internal/utils` — the Jalali conversion, round-tripped over every day of 1400–1410 and pinned against dates the calendar API publishes.
- `internal/middleware` — CORS origin matching (including `POST,DELETE` and `X-History-Token` for the history preflight), the live-vs-static cache-control split, and the abuse controls: heavy-path classification (`/history` included), the read-only method and query-size guards (writes admitted on the `/history` subtree only, `PUT`/`PATCH` refused even there, `/historyx` not inside it), concurrency shedding and slot release, the heavy budget draining before the global one, and both halves of the proxy-trust behaviour (a rotating forged `X-Forwarded-For` must not mint fresh rate-limit keys; a genuinely trusted proxy's forwarded address must still be honoured).

Nothing in the suite touches Nominatim, Overpass or a real Redis (history tests use `miniredis`, an in-process Go implementation), so it runs offline and deterministically.
