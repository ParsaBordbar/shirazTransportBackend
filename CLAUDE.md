# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Shiraz Metro API — a Go REST API serving data for the Shiraz (Iran) metro network: lines, stations, schedules, fares, trip planning, GeoJSON and OpenStreetMap data. The active version is **v2**; `v1/` is an older iteration. All commands below assume you are working inside `v2/`.

## Commands

```bash
# Run the server (the JSON datasets are embedded, so any working directory works)
cd v2 && go run ./cmd/main.go

# Build
cd v2 && go build ./cmd/main.go

# Run all tests
cd v2 && go test ./...

# Run a single package's tests
cd v2 && go test ./internal/services/...

# Regenerate Swagger docs (requires swag CLI)
cd v2 && swag init -g cmd/main.go
```

## Environment

Configuration comes from a `.env` file in `v2/` or from real environment variables:

| Variable        | Required | Default | Description |
|-----------------|----------|---------|-------------|
| `OSM_URL`       | Yes      | —       | Base URL for Nominatim API (e.g. `https://nominatim.openstreetmap.org`) |
| `PORT`          | No       | `8080`  | Listening port |
| `PUBLIC_HOST`   | No       | request `Host` | Host Swagger "Try it out" targets. Set on a platform that terminates TLS upstream. |
| `RATE_LIMIT`    | No       | `120`   | Requests per minute per client IP. `0` disables the limiter. |
| `CORS_ORIGINS`  | No       | `*`     | Comma-separated allowed origins. localhost (any port, incl. `127.0.0.1`, `[::1]`, `*.localhost`) is allowed on top of whatever is listed, so pinning this to a production domain never breaks local UI development. |
| `RATE_LIMIT_HEAVY` | No    | `RATE_LIMIT`/4 | Tighter per-IP budget for the CPU/upstream-bound endpoints (`/trip`, `/stations/search`, `/stations/nearby`, `*/geojson`, `/osm/*`, `/schedules/calculate`, `/swagger`). `0` disables it. |
| `MAX_CONCURRENT` | No     | `256`   | Ceiling on requests in flight process-wide; excess is rejected with `503` rather than queued. `0` disables it. |
| `MAX_QUERY_BYTES` | No    | `1024`  | Longest accepted query string; longer gets `414` before any handler parses it. `0` disables it. |
| `TRUSTED_PROXIES` | No    | —       | Comma-separated IPs/CIDRs whose `X-Forwarded-For` may be believed; `*` trusts any peer. **Unset means the header is ignored** and rate limiting keys on the socket peer. See below. |
| `CALANDER_API`  | No       | —       | Base URL of the Iranian public-holiday calendar (pipe2time.ir). Unset means every day runs the weekday timetable. Spelling matches the deployed `.env`. |
| `REDIS_URL`     | No       | —       | Reserved; not used by any code path yet. |

The server fails to start if `OSM_URL` is not set.

`TRUSTED_PROXIES` is the one setting that is wrong by default in both directions, so it has to match the deployment:

- **Behind a proxy** (Render, Fly, any platform terminating TLS upstream) — set it. The socket peer is the proxy, so leaving it unset collapses every client onto one rate-limit bucket and they throttle each other. Render's proxy pool has no stable address to enumerate, so `render.yaml` sets `*`, which is safe precisely because the container is not directly reachable.
- **Directly exposed** — leave it unset. `X-Forwarded-For` is then ignored. Trusting it here would let one attacker present a fresh client IP on every request and walk straight past the limiter.

The decision lives in `fiber.Config` (`ProxyHeader` + `EnableTrustedProxyCheck` + `TrustedProxies`, built by `fiberConfig()` in `cmd/main.go`); the limiter's key generator just calls `c.IP()` and inherits it.

## Architecture

### Startup sequence (`v2/cmd/main.go`)
1. `configs.LoadEnv()` — env/`.env`, fails fast on missing `OSM_URL`.
2. `configs.LoadAll()` — decodes every embedded JSON dataset into the `configs.*` globals.
3. `store.Build()` — builds the immutable indexes and the weighted station graph, and **validates dataset invariants**. A bad dataset aborts startup instead of producing a silently unroutable network.
4. `services.StartNominatimCache()` — non-blocking; the listener binds immediately and the cache warms in the background.
5. Middleware → `/` banner → `/swagger/*` → `routes.Register` → JSON 404 fallback.
6. Listen in a goroutine, then block on SIGTERM/SIGINT for a 10s graceful drain.

### Data layer (no database)
All metro data is static JSON in `v2/internal/configs/`, compiled into the binary with `//go:embed *.json`:
- `lineOneStations.json` / `lineTwoStations.json` → `configs.LineOneStations` / `configs.LineTwoStations`
- `lines.json` → `configs.MetroLines`
- `fares.json` → `configs.MetroFares`
- `metroSchedule.json` / `lineTwoSchedule.json` → `configs.MetroSchedules` / `configs.LineTwoSchedules`, reached through `configs.ScheduleFor(lineID)`
- `networkInfo.json` → `configs.MetroNetworkInfo`
- `busStops.json` → `configs.BusStops` — one record per physical bus stop (`BS-nnn`), spelling variants as `aliases`, a hand-verified `metro_station_id` where the stop stands at a metro station. No coordinates exist upstream yet; `lat`/`lon` are reserved for an OpenStreetMap match.
- `busRoutes.json` → `configs.BusRoutes` — routes as ordered `stop_id` references, each under the spelling that route's published listing used. No timetables exist upstream.

To add a station or change data, edit the JSON — no migration. Because the files are embedded, a data change requires a rebuild, not just a restart.

### `internal/store` — the index layer
Built once at startup, read-only afterwards, so handlers never rescan slices:

- `StationByID` / `StationByName` — O(1) lookup
- `AllStations` / `StationsOnLine` / `Interchanges` — shared immutable slices (**never `append` to these**; copy first)
- `IndexOnLine`, `LineByID`, `FareByID`, `PartnersOf`
- `Neighbors(id) []Edge` — the weighted graph: `EdgeRide` edges between consecutive stations, `EdgeTransfer` edges (`TransferMinutes = 5`) between interchange pairs
- `TravelMinutes(lineID, startIdx, destIdx)` — the single source of truth for segment durations, shared by the trip planner and the timetable calculator. Line 1 hops are measured values from v1; Line 2 hops are fitted to the published poster (قهرمانان 06:00 → شهدای عادل‌آباد 06:03 → بسیج 06:08 → امام حسین 06:12, and 06:20 → 06:24 → 06:29 back), with only the split across دولت/رحمت interpolated
- `BusRoutes` / `BusRouteByID` / `BusStops` / `BusStopByID` / `BusStopByName` / `BusRouteStopIDs` / `BusStopsAtMetro` / `BusRoutesAtMetro` — the bus index (`store/bus.go`). Every spelling of a stop is folded by `BusStopKey` (`busStopFixes` collapses بولوار/بلوار, چهار راه/چهارراه, the (ع) honorific and recurring typos on top of `utils.FoldPersian`, then strips spaces) and mapped to the stop's ID, so a rider's input finds the stop however it is written. Bus inputs are always bus stops; metro station IDs are outputs only.
- `Generation()` — a counter bumped at the end of each successful `Build()`. Everything the store exposes is immutable between generations, which is what lets `services` cache values derived from it and know when to recompute

`Build()` rejects: empty or duplicate station IDs, a `line_id` that disagrees with the file it came from, non-contiguous `order` values, and interchange references that cannot be resolved. For buses it rejects a duplicate stop or route ID, two stops whose spellings fold to the same key, a route with fewer than two stops or non-contiguous orders, a call referencing an unknown `stop_id` or a spelling that stop does not answer to, and a `metro_station_id` naming an unknown station.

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
- **Request guard** — the API is read-only, so anything that is not `GET`/`HEAD`/`OPTIONS` gets `405` and an oversized query string gets `414`, both before a handler parses anything.

Both limiters use a **sliding** window, not Fiber's default fixed one: a fixed window resets on a wall-clock boundary, so a client that spends its budget just before the reset and again just after pushes 2× the nominal rate through in an instant.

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

### Services
- **`osm.service.go`** — Nominatim. `StartNominatimCache()` returns immediately and warms in a goroutine (4 attempts, exponential backoff), then refreshes weekly. Handlers use `GetCachedStations()`, never the legacy live `FetchStations()`.
- **`overpass.service.go`** — Overpass API with mirror fallback (three public mirrors in order).
- **`overpass.cache.go`** — 24h TTL cache in front of Overpass. The mutex is deliberately held across the fetch so a burst of concurrent requests collapses into one upstream call; on error it serves stale data rather than failing.
- **`trip.service.go`** — **Dijkstra** (`container/heap`) over `store`'s weighted graph, minimising minutes, not hops. Returns per-line steps, ride vs transfer minutes, route distance, step-free accessibility and the cheapest covering fare. `TripOptions{Wheelchair}` is a *routing* input, not a label: `stepFreeEdge` blocks transfer edges at stations without step-free access, so an accessible route can change lines somewhere else instead. It deliberately does not block riding *through* an inaccessible station — the rider never leaves the train — which is also how the `step_free_accessible` flag is computed.
- **`tripSchedule.service.go`** — places a finished plan on the clock: first train after the rider reaches each platform, the wait before it, and the arrival. Uncached on purpose — a departure time is exactly the unbounded key space `memo.go` warns about (1440 × stations²), and the overlay is a few map lookups over an already-cached plan.
- **`journey.service.go`** — door-to-door. Resolves each coordinate to the nearest few stations, plans every pair, and keeps the lowest walk + ride + walk total, so it can board a station that is not the closest. Coordinates never reach a cache key: they are resolved to station IDs first, the same rule that keeps `PlanTrip` bounded.
- **`gtfs.service.go`** — the network as a GTFS static feed (zip), memoized on `store.Generation()` **and** `CalendarGeneration()`, since `calendar_dates.txt` is built from the holiday cache. Stop times come from `store.TravelMinutes`, so the feed and `/trip` cannot disagree about a ride. Only operational lines are exported: a feed asserts that service runs. A line closed on a service day (Line 2 on holidays) simply gets no trips under that `service_id`. Because Fridays are ordinary days, weekday service runs all seven days in `calendar.txt` and each holiday appears in `calendar_dates.txt` as a **pair** of exceptions — removed from weekday, added to holiday — or a consumer would run both timetables on the same date.
- **`schedule.service.go`** — `CalculateSchedule` (timetable between two stations on one line) and `NextTrains`. Uses `Asia/Tehran`, falling back to a fixed `+03:30` zone when zoneinfo is absent from the container. The `*On` variants take a `*bool` holiday override: **nil means "ask the calendar"**, which is what moved the holiday decision off the client. Every timetable read goes through `lineTimetable(lineID, forward, holiday)`, which returns the per-station table **and the line's headway**: Line 1 runs every 5 minutes with a reduced holiday table, Line 2 every 40 minutes with **empty holiday tables, because it does not run on public holidays**. That distinction is typed: `errNoTimetable` (the line publishes nothing) versus `errLineClosed` (published, but not today), and a closed line is an *answer* — an empty schedule with a `note` — not a 400. The lookup is scoped to the station's own line because the tables are keyed by station *name* and the interchange carries the same name on both lines; `ServiceDay.closed_lines` lists the lines shut on a given day while `closed` stays network-wide.
- **`calendar.service.go`** — Iranian public-holiday calendar, cached ~6 months. Two upstream traps are handled: `/api/:year/events.json` covers Farvardin only (the full year is `/api/:year/index.json`), and the cache holds three Jalali years because a Jalali year runs March to March, so "this year" alone leaves a gap either side of Nowruz. Holidays are indexed by the event's own Gregorian `mDate`, so a lookup never depends on a conversion. **Fridays are ordinary service days** — only dates the calendar marks switch the timetable. A cold or unconfigured cache answers "weekday", which is the safe failure: it never tells a rider a train is not running when it is.
- **`search.service.go`** — ranked bilingual search with Persian/Arabic character folding (ی/ي, ک/ك, diacritics, ZWNJ). The folding itself is `utils.FoldPersian`, shared with the bus stop index.
- **`bus.service.go`** — the bus network. `ResolveBusStop` turns input into one stop: an ID, an exact spelling, or a partial that matches exactly one stop; an ambiguous name is a typed error carrying candidates, which the handler turns into a 400 rather than a guess. `PlanBusTrip` is Dijkstra over (route, position) states: riding to the adjacent stop costs 1, changing route at the same stop costs `busTransferCost` (1000), so the answer has the fewest changes first and the fewest stops second — the only defensible ordering when no timetable exists to count minutes. Routes are assumed bidirectional. The trip is not cached — both ends resolve to stop IDs first and the search is a few thousand heap operations — but the stop→positions index is memoized on `store.Generation()`. `BusAtMetroStation` is the one metro→bus bridge, served under `/stations/:id/bus` and `/bus/connections`.
- **`geo.service.go`** — haversine `NearbyStations`, plus GeoJSON `FeatureCollection` output with simplestyle-spec colours.
- **`network.service.go`** — neighbour lookup and network-wide statistics.

### Jalali dates (`utils/jalali.util.go`)
Conversion uses the breaks-table algorithm, not the naive 33-year cycle: the Jalali leap pattern shifts at documented break years, and the cycle arithmetic drifts by a day around some new years. It is verified against every `jDate`/`mDate` pair the calendar API publishes (220 for one year, zero mismatches) plus a full round trip over 1400–1410. Only the month-grid rendering needs it; holiday lookups key on the upstream's Gregorian date directly.

### Fare products
`fares.json` prices several kinds of product. `trips` (a fixed number of journeys) and `period` (valid for a span of time) both mean the price is **not** the cost of one ride, and `requires_id` means it is not available to every rider. `isSingleJourneyFare` is the one predicate that decides this, shared by the trip planner's "cheapest covering fare" and the GTFS `fare_attributes` table — without it a monthly pass gets quoted as the price of a single journey.

### Station ID format
Station IDs follow the pattern `L1-01` (line 1) and `L2-05` (line 2). Line 2's six stations are the operational ones (قهرمانان، شهدای عادل‌آباد، دولت، رحمت، بسیج، امام حسین); استقلال, opened between بسیج and امام حسین in 2026, is not in the dataset yet, and the remaining stations toward میانرود are unbuilt. Coordinates are the matching OpenStreetMap station node, recorded per station in `osm_node_id` so a later edit can be re-checked against the source instead of re-guessed. Interchange stations declare each other via `interchange_with`, which accepts either a station ID or a line ID; `store` resolves a line ID to the geographically nearest reciprocal interchange and records the edge in both directions.

### API surface (`/api/v2`)

| Route | Description |
|-------|-------------|
| `GET /health` | Liveness + dataset/cache readiness |
| `GET /info` | Network-wide metadata |
| `GET /stats` | Counts, per-line stats, bounding box |
| `GET /lines` | All lines |
| `GET /lines/:lineId` | Single line (`line1`, `line2`) |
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
| `GET /stations/:stationId/bus` | Bus stops and routes at a metro station |
| `GET /interchanges` | All interchange stations |
| `GET /fares` | Fare types and prices |
| `GET /fares/:fareId` | Single fare |
| `GET /trip` | Trip plan. Ends given as station IDs (`origin`/`dest`) or coordinates (`from_lat`/`from_lon`, `to_lat`/`to_lon`), mixable. `wheelchair=true` routes step-free; `depart_at=HH:MM` adds boarding/arrival times and the wait |
| `GET /schedules` | Full schedule dump |
| `GET /bus/routes` | All city bus routes (number, ends, stop count). `?stop=BS-042` or `?stop=<name>` — only routes calling at that bus stop |
| `GET /bus/routes/:routeId` | One bus route with its ordered stop list; each call carries a `stop_id` |
| `GET /bus/stops` | Every bus stop with the routes serving it (`?limit=`) |
| `GET /bus/stops/search?q=` | Ranked stop search, Persian folding (`?limit=`) |
| `GET /bus/stops/:stopId` | One bus stop (`BS-042`): aliases, routes, metro station if it stands at one |
| `GET /bus/connections` | Every metro station with the bus stops and routes at it |
| `GET /bus/trip?from=&to=` | Bus itinerary between two bus stops (ID or name): fewest changes, then fewest stops |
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
| `GET /stations` | **Legacy** live Nominatim lookup |
| `GET /swagger/*` | Swagger UI |

Route ordering in `routes.go` matters: every literal `/stations/...` path must be registered **before** `/stations/:stationId`, or the wildcard swallows it.

### Errors
All handlers return `models.APIError{error, code, details}`. Helpers live in `handlers/common.handler.go`: `badRequest` (400), `notFound` (404), `unavailable` (503), `upstreamFailed` (502).

### Swagger
Docs are generated via `swaggo/swag` from godoc annotations on each handler; output lives in `v2/docs/`. Re-run `swag init -g cmd/main.go` after adding or changing annotations. `docs.SwaggerInfo.Host` **and** `.Schemes` are set per request so "Try it out" works on whatever domain the API is deployed to — the scheme is pinned to the one the request arrived on (honouring `X-Forwarded-Proto`), because Swagger UI calls the first scheme in the list and advertising `http` first would make an HTTPS deployment fire blocked mixed-content requests.

All 44 registered routes carry a `@Router` annotation; a route without one is invisible in the UI even though it serves traffic.

## Deployment

`deploy/deploy.sh user@host` cross-compiles a static Linux binary, ships it, restarts the systemd unit and polls `/api/v2/health`, restoring the previous binary if the check fails. The binary is the whole deployment — every dataset is `go:embed`ed — so there is no config or asset directory to sync, and a data change means a rebuild.

The script runs `go test ./...` first on purpose: `store.Build()` aborts startup on a bad dataset, so an unvalidated station JSON would land as a crash loop on the server instead of a failure on the laptop.

`deploy/shiraz-metro.service` reads its environment from `/etc/shiraz-metro/env` (root-owned, 0600) and is heavily sandboxed — the process reads and writes nothing at runtime. Install `tzdata` on the host or `Asia/Tehran` silently degrades to a fixed `+03:30`.

## Tests

`go test ./...` covers three things:

- `internal/store` — validates the shipped datasets against every invariant `Build()` enforces, plus graph connectivity, bidirectional transfers, `TravelMinutes` symmetry and the Line 2 segment costs against the published timetable. **This is the test that fails when someone hand-edits the station JSON.**
- `internal/routes` — boots the real middleware stack and router in-process and asserts every offline route (both lines' schedules included) returns valid JSON `200`, that literal `/stations/...` paths still beat the `:stationId` wildcard, and that errors keep the `APIError` shape.
- `internal/services` — that every cached answer equals a fresh computation, that the caches invalidate when `store.Build()` advances the generation, that `PlanTrip` rejects unknown station IDs *before* they can become cache keys, and benchmarks for the hot paths. `schedule_test.go` pins the Line 2 timetable to the operator's poster (first/last train per direction, 40-minute headway, both directions at بسیج, empty-with-note on holidays, the two امام حسین records answering only for their own line). `planning_test.go` covers the newer planning modes: a wheelchair route refuses inaccessible ends and caches separately from the unconstrained one, a schedule counts the wait and refuses to invent a departure after the last train, a coordinate journey's parts sum to its door-to-door total, and the GTFS feed's IDs all resolve with monotonic stop times.
- `internal/services` (bus, `bus_test.go`) — each leg is a contiguous run of its route's stops and legs chain first-stop to last-stop, a direct route beats any transfer, itineraries are symmetric, ID / exact spelling / alias / Arabic-yeh input resolve to the same stop, a metro ID is *not* a bus stop, ambiguous names carry candidates, spelling variants fold to one stop, exact spellings rank first, the route filter agrees with the stop record, and the positions memo follows the store generation.
- `internal/store` (bus) — every call resolves by ID and by its spelling to the same stop, every stop is served, metro links resolve in both directions, and the published spelling variants fold to one key.
- `internal/utils` — the Jalali conversion, round-tripped over every day of 1400–1410 and pinned against dates the calendar API publishes.
- `internal/middleware` — CORS origin matching, the live-vs-static cache-control split, and the abuse controls: heavy-path classification, the read-only method and query-size guards, concurrency shedding and slot release, the heavy budget draining before the global one, and both halves of the proxy-trust behaviour (a rotating forged `X-Forwarded-For` must not mint fresh rate-limit keys; a genuinely trusted proxy's forwarded address must still be honoured).

Nothing in the suite touches Nominatim or Overpass, so it runs offline and deterministically.
