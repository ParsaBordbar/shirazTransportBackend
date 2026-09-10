# Shiraz Metro API

Open REST API for the Shiraz (Iran) metro network — lines, stations, schedules, fares, trip planning, GeoJSON and OpenStreetMap data.

No API key. No database. No auth. Every endpoint is a public `GET`.

The active version is **v2** (`v2/`). `v1/` is an earlier iteration, kept for reference.

---

## Quick start

```bash
cd v2
cp .env.example .env      # OSM_URL is required; the defaults cover the rest
go run ./cmd/main.go
```

Then:

- API — <http://localhost:8080/api/v2/health>
- Swagger UI — <http://localhost:8080/swagger/>
- OpenAPI JSON — <http://localhost:8080/swagger/doc.json>

The station datasets are compiled into the binary with `go:embed`, so the server
starts from any working directory. It also means **a data change needs a rebuild,
not just a restart**.

### Docker

```bash
docker build -t shiraz-metro-api .
docker run -p 8080:8080 -e OSM_URL=https://nominatim.openstreetmap.org shiraz-metro-api
```

---

## Deploying to a VPS

The binary is the entire deployment. `CGO_ENABLED=0` makes it static, so it runs
on any Linux of the same architecture regardless of libc, and every dataset is
`go:embed`ed, so there is no config directory, asset folder or database to sync.

### One-time server setup

```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin shirazmetro
sudo apt install -y tzdata ca-certificates   # apk add on Alpine

# Secrets: root-owned, service-readable, nothing else.
sudo mkdir -p /etc/shiraz-metro
sudo tee /etc/shiraz-metro/env >/dev/null <<'ENV'
OSM_URL=https://nominatim.openstreetmap.org
PORT=8080
RATE_LIMIT=120
CORS_ORIGINS=*
MAX_CONCURRENT=256
# Set ONLY if a reverse proxy fronts this app — see the warning below.
# TRUSTED_PROXIES=127.0.0.1
ENV
sudo chmod 600 /etc/shiraz-metro/env

sudo cp deploy/shiraz-metro.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now shiraz-metro
```

`tzdata` matters: without it `time.LoadLocation("Asia/Tehran")` fails and the
schedule endpoints fall back to a fixed `+03:30` zone, which is correct today but
silently wrong the day Iran changes its offset.

### Every deploy after that

```bash
./deploy/deploy.sh user@your-server
DEPLOY_ARCH=arm64 ./deploy/deploy.sh user@your-server   # Ampere / Graviton / Pi
```

The script runs `go test ./...`, cross-compiles, uploads to `/tmp`, installs
atomically over the live path, restarts the unit, and polls `/api/v2/health`.
**If the health check fails it restores the previous binary and prints the last
30 journal lines**, so a bad build costs seconds of downtime rather than an
outage that lasts until you notice.

Gating on the tests is not ceremony: `store.Build()` validates the dataset
invariants and *aborts startup* on a bad station JSON. Catching that locally beats
catching it as a crash loop on the server.

### Reverse proxy and `TRUSTED_PROXIES`

Behind nginx or Caddy, the socket peer is the proxy — so **every client collapses
into one rate-limit bucket and they throttle each other** unless you set
`TRUSTED_PROXIES` to the proxy's address. Directly exposed, leave it unset:
trusting `X-Forwarded-For` there lets one attacker mint a fresh client IP per
request and walk past the limiter entirely.

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host              $host;
    proxy_set_header X-Real-IP         $remote_addr;
    proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

With that in place set `TRUSTED_PROXIES=127.0.0.1` in `/etc/shiraz-metro/env`.
`X-Forwarded-Proto` is what pins Swagger's "Try it out" to `https`, so leaving it
out makes the docs fire blocked mixed-content requests on an HTTPS site.

### Checking on it

```bash
sudo systemctl status shiraz-metro
sudo journalctl -u shiraz-metro -f
curl -s localhost:8080/api/v2/health | jq
```

---

## Wiring up a frontend

CORS is open. The default `CORS_ORIGINS=*` allows every origin, and **localhost is
allowed on any port even when `CORS_ORIGINS` is pinned to a production domain** —
so a deployed instance stays usable from a local dev server.

```js
const API = "http://localhost:8080/api/v2";

const res  = await fetch(`${API}/trip?origin=L1-01&dest=L2-05`);
const plan = await res.json();
```

Details worth knowing:

- **Allowed methods** — `GET`, `HEAD`, `OPTIONS`. Preflight is cached 12h.
- **Request headers** — `Origin`, `Content-Type`, `Accept`, `X-Requested-With`, `Authorization` all pass preflight.
- **Readable response headers** — `X-Request-Id`, `Retry-After`, `ETag`, `Content-Length`. Log `X-Request-Id` in the UI and it will match the server log line for the same request.
- **Rate limit** — 120 req/min per IP by default, `429` with `{"code":"rate_limited"}` when exceeded. A hot-reloading UI that fans out across many endpoints can trip it; set `RATE_LIMIT=0` in `.env` while developing.
- **Caching** — static datasets carry `Cache-Control: public, max-age=3600` plus an `ETag`, so a repeat fetch returns `304`. Live endpoints (health, OSM, nearby, next departures) use `max-age=300`.
- **Errors** — every failure is the same shape, so one handler covers all of them:

  ```json
  { "error": "station not found: NOPE", "code": "not_found", "details": "" }
  ```

  Codes: `bad_request` (400), `not_found` (404), `rate_limited` (429), `upstream_failed` (502), `unavailable` (503).

---

## Environment

Read from `v2/.env` or real environment variables.

| Variable       | Required | Default        | Description |
|----------------|----------|----------------|-------------|
| `OSM_URL`      | **Yes**  | —              | Nominatim base URL. Server exits at startup without it. |
| `PORT`         | No       | `8080`         | Listening port. |
| `PUBLIC_HOST`  | No       | request `Host` | Host Swagger "Try it out" targets. Set only behind a proxy that rewrites `Host`. |
| `RATE_LIMIT`   | No       | `120`          | Requests per minute per client IP. `0` disables. |
| `CORS_ORIGINS` | No       | `*`            | Comma-separated allow-list. localhost is always allowed on top of it. |
| `CALANDER_API` | No       | —              | Iranian public-holiday calendar base URL (`https://hmarzban.github.io/pipe2time.ir`). Unset means every day runs the weekday timetable. |
| `REDIS_URL`    | No       | —              | Reserved; unused by any code path. |

---

## Endpoints

Base path `/api/v2`.

| Route | Description |
|-------|-------------|
| `GET /health` | Liveness + dataset/cache readiness |
| `GET /info` | Network-wide metadata |
| `GET /stats` | Counts, per-line stats, bounding box |
| `GET /lines` | All lines |
| `GET /lines/:lineId` | Single line (`line1`, `line2`) |
| `GET /lines/:lineId/stations` | Ordered station list |
| `GET /lines/:lineId/schedule` | Schedule (weekday/holiday, forward/backward, headway) |
| `GET /lines/:lineId/geojson` | Line as a GeoJSON FeatureCollection |
| `GET /stations/all` | All stations; `?line=&interchange=&wheelchair=` filters |
| `GET /stations/search?q=` | Ranked bilingual search (`?line=`, `?limit=`) |
| `GET /stations/nearby?lat=&lon=` | Nearest stations (`?radius=` metres, `?limit=`) |
| `GET /stations/geojson` | All stations as GeoJSON |
| `GET /stations/osm` | Cached Nominatim station data |
| `GET /stations/osm/status` | Cache metadata (count, age) |
| `GET /stations/:stationId` | Single station detail |
| `GET /stations/:stationId/neighbors` | Adjacent stations and transfer edges |
| `GET /stations/:stationId/bus` | Bus stops and routes at a metro station |
| `GET /stations/:stationId/bus` | Bus stops and routes at a metro station |
| `GET /interchanges` | All interchange stations |
| `GET /fares` | Fare types and prices |
| `GET /fares/:fareId` | Single fare |
| `GET /trip` | Trip plan. Station IDs (`origin`/`dest`) or coordinates (`from_lat`/`from_lon`, `to_lat`/`to_lon`), `?wheelchair=`, `?depart_at=HH:MM` |
| `GET /bus/routes` | All city bus routes (number, ends, stop count). `?stop=BS-042` or `?stop=<name>` — only routes calling at that bus stop |
| `GET /bus/routes/:routeId` | One bus route with its ordered stop list; each call carries a `stop_id` |
| `GET /bus/stops` | Every bus stop with the routes serving it (`?limit=`) |
| `GET /bus/stops/search?q=` | Ranked stop search, Persian folding (`?limit=`) |
| `GET /bus/stops/:stopId` | One bus stop (`BS-042`): aliases, routes, metro station if it stands at one |
| `GET /bus/connections` | Every metro station with the bus stops and routes at it |
| `GET /bus/trip?from=&to=` | Bus itinerary between two bus stops (ID or name): fewest changes, then fewest stops |
| `GET /schedules` | Full schedule dump |
| `GET /schedules/calculate?origin=&dest=` | Timetable between two stations |
| `GET /schedules/next?station=` | Next departures from a station |
| `GET /calendar/month?year=&month=` | One Jalali month, ready to render (defaults to now) |
| `GET /calendar/year?year=` | All twelve months of a Jalali year |
| `GET /calendar/holidays?year=` | Cached public holidays |
| `GET /calendar/service?date=` | Which timetable runs on a date, and why |
| `GET /calendar/status` | Holiday cache metadata |
| `GET /geojson` | Whole network as GeoJSON |
| `GET /gtfs.zip` | Whole network as a GTFS static feed |
| `GET /osm/overpass/{stations,lines,entrances,amenities}` | Cached Overpass data |
| `GET /stations` | **Legacy** live Nominatim lookup |

Station IDs follow `L1-01` (line 1) and `L2-05` (line 2).

### Examples

```bash
curl 'http://localhost:8080/api/v2/health'
curl 'http://localhost:8080/api/v2/stations/search?q=zandiyeh'
curl 'http://localhost:8080/api/v2/stations/nearby?lat=29.61&lon=52.53&radius=2000'
curl 'http://localhost:8080/api/v2/trip?origin=L1-01&dest=L2-05'
curl 'http://localhost:8080/api/v2/schedules/next?station=L1-01'
```

`/trip` returns per-line steps with ride vs transfer minutes, route distance,
step-free accessibility and the cheapest covering fare:

```json
{
  "origin": "L1-01",
  "destination": "L2-05",
  "total_stops": 14,
  "transfers": 1,
  "steps": [
    {
      "line": "line1",
      "kind": "ride",
      "from": "L1-01", "from_name": "Shahid Dastgheib",
      "to": "L1-11",   "to_name": "Zandiyeh",
      "stops": 10, "minutes": 20, "distance_km": 9.51,
      "direction": "toward Ehsan",
      "line_color": "#E63946"
    }
  ]
}
```

### Planning a trip

`/trip` takes each end as a station ID or as coordinates, and the two can be
mixed. With coordinates it tries the nearest few stations at each end and keeps
the pair with the lowest **walk + ride + walk** total, so the answer sometimes
boards a station that is not the closest one — which is usually the right call.

```bash
# station to station
curl 'http://localhost:8080/api/v2/trip?origin=L1-01&dest=L2-05'

# door to door
curl 'http://localhost:8080/api/v2/trip?from_lat=29.6100&from_lon=52.5300&to_lat=29.5600&to_lon=52.5900'

# step-free only — refuses rather than routing you through a station with no lift
curl 'http://localhost:8080/api/v2/trip?origin=L1-01&dest=L2-06&wheelchair=true'

# with real departure times
curl 'http://localhost:8080/api/v2/trip?origin=L1-01&dest=L1-12&depart_at=08:07'
```

`wheelchair=true` changes the **route**, not just a label: transfers at stations
without step-free access are removed from the graph, so the planner can change
lines somewhere else instead. Riding *through* an inaccessible station is still
allowed — the rider never leaves the train. If either end has no step-free
access the request is refused with the reason.

`depart_at=HH:MM` (omit the value for "now", `Asia/Tehran`) adds a `schedule`
block with the first train after you reach each platform:

```json
{
  "schedule": {
    "depart_after": "08:07",
    "board_at": "08:10",
    "arrive_at": "08:32",
    "wait_minutes": 3,
    "total_minutes": 25,
    "timetabled": true
  }
}
```

Waiting for a train is journey time, which the plan's own `total_minutes` does
not count — that is the whole point of the block. Two honesty rules: after the
last train it returns a note and **no** arrival rather than a fabricated one, and
a leg on a line that does not run that day (Line 2 closes on public holidays)
returns a note and no arrival too, rather than a departure that never comes. Time-aware responses
are sent `Cache-Control: no-store`; without `depart_at` the plan is pure dataset
and keeps the full cache window.

### Holidays and the calendar tab

Which timetable runs on a given day is a fact about the Iranian public calendar,
and it used to be pushed onto the client as `?holiday=true` — a flag only a
caller shipping its own holiday list could get right. The server now answers it.

```bash
# what runs today, and why
curl 'http://localhost:8080/api/v2/calendar/service'

# ask about another date
curl 'http://localhost:8080/api/v2/calendar/service?date=2027-03-21'
```

```json
{
  "date": "2027-03-21",
  "jalali": "1406/01/01",
  "weekday": "Sunday",
  "service": "holiday",
  "holiday": true,
  "occasions": ["1 فروردین جشن نوروز/جشن سال نو"],
  "closed": false,
  "source": "calendar"
}
```

`/schedules/next` and `/schedules/calculate` resolve the same way and return the
decision in a `day` block, so a UI can label the timetable it is showing. Pass
`?date=YYYY-MM-DD` to ask about another day. `?holiday=true|false` still forces a
timetable and comes back as `source: "override"`, so a client can always tell a
real holiday from its own override.

**Fridays are ordinary service days.** Only the dates the calendar marks switch
the timetable — a Friday that is also a public holiday switches, a Friday that is
not does not. `closed` is reported for completeness and is false in practice: a
public holiday runs the reduced holiday timetable rather than closing the
network.

For a calendar tab, `/calendar/month` returns a month ready to draw — no Jalali
arithmetic needed on the client:

```bash
curl 'http://localhost:8080/api/v2/calendar/month?year=1405&month=1'
```

```json
{
  "jalali_year": 1405, "jalali_month": 1,
  "month_name": "فروردین", "month_name_en": "Farvardin",
  "gregorian_span": "21 March 2026 – 20 April 2026",
  "leading_blanks": 0,
  "holidays": 7,
  "days": [
    { "date": "2026-03-21", "jalali_day": 1, "weekday": "Saturday",
      "holiday": true, "occasions": ["1 فروردین جشن نوروز/جشن سال نو"] }
  ]
}
```

`leading_blanks` is how many empty cells to draw before day 1 in a
**Saturday-first** grid. `/calendar/year` returns all twelve months in the same
shape, and `/calendar/holidays?year=1405` the flat list.

The calendar is fetched from `CALANDER_API` in the background and cached for
about six months — public holidays for a year are published once and effectively
never change. Three Jalali years are held, because a Jalali year runs March to
March and "this year" alone leaves a gap either side of Nowruz. While the cache
is cold, or when `CALANDER_API` is unset, every day comes back as an ordinary
weekday with `source: "assumed"` — the safe failure, since it never tells a rider
a train is not running when it is. `/calendar/status` shows what is cached.

### City buses

The bus network ships in the same binary as the metro: 66 routes over 659
stops, transcribed from the operator's published route table. The source
publishes stop *sequences* only — no coordinates, no timetable — so the bus
endpoints answer "which bus, from where, changing where", never "when".

Stops are first-class records with their own IDs (`BS-001` …), and every bus
endpoint takes a bus stop, by ID or by name. Metro stations never appear as
bus inputs; the two networks meet only in the outputs (`metro_station_id` on a
stop, `/bus/connections`, `/stations/:id/bus`).

```bash
# find a stop, then the routes calling at it
curl 'http://localhost:8080/api/v2/bus/stops/search?q=نمازی'
curl 'http://localhost:8080/api/v2/bus/routes?stop=BS-042'

# one route with its stop list
curl 'http://localhost:8080/api/v2/bus/routes/70'

# fewest-changes itinerary between two stops, by ID or by name
curl 'http://localhost:8080/api/v2/bus/trip?from=BS-042&to=BS-311'
curl 'http://localhost:8080/api/v2/bus/trip?from=پایانه%20نمازی&to=شهرک%20گلستان'

# metro → bus: which stops and routes are at Namazi station
curl 'http://localhost:8080/api/v2/stations/L1-13/bus'
```

`/bus/trip` answers with one leg per bus — the route ID and the stops ridden
from boarding to alighting — and nothing else:

```json
{
  "from": { "id": "BS-042", "name": "پایانه نمازی" },
  "to":   { "id": "BS-379", "name": "شهرک گلستان" },
  "transfers": 1,
  "legs": [
    { "route_id": "109", "route_name": "خط ۱۰۹", "stops": [ { "id": "BS-042", "name": "پایانه نمازی" }, "…", { "id": "BS-201", "name": "میدان معلم" } ] },
    { "route_id": "150", "route_name": "خط ۱۵۰", "stops": [ { "id": "BS-201", "name": "میدان معلم" }, "…", { "id": "BS-379", "name": "شهرک گلستان" } ] }
  ]
}
```

It minimises changes first and stops second, and assumes every route runs both
ways along its published stop list. A name is accepted when it is an
exact published spelling or a partial that matches exactly one stop; anything
ambiguous is a `400` listing the candidates, so a client never gets a guess.

One stop is spelled many ways across the published table (بولوار/بلوار,
ولی عصر/ولیعصر, فخر آباد/فخرآباد, plus recurring typos). `busStops.json` holds
one record per physical stop with the extra spellings as `aliases`, and
`busRoutes.json` references stops by `stop_id` under whichever spelling that
route's listing used. Every spelling is folded and indexed, which is what lets
a rider type either form and what lets a transfer be found between two routes
that spell a shared stop differently.

Which stops stand at a metro station is a hand-verified `metro_station_id` on
the stop record, not a name match: the downtown terminal پایانه شهید دستغیب is
near Shahcheragh, nowhere near the airport station of the same name, and a bare
street name like بلوار رحمت says nothing about where on the boulevard the stop
is. `store.Build()` refuses a route that references an unknown `stop_id` or a
spelling the stop does not answer to, two stops whose names fold together, and
a link to an unknown metro station.

### GTFS feed

`GET /gtfs.zip` returns the network as a GTFS static feed — the format
OpenTripPlanner, Transitland, Navitia and mapping apps consume directly.

```bash
curl -O http://localhost:8080/api/v2/gtfs.zip
unzip -l gtfs.zip
```

Public holidays ride along: weekday service runs all seven days in `calendar.txt`
and each holiday appears in `calendar_dates.txt` as a pair of exceptions —
removed from weekday service, added to holiday service — which is how GTFS
expresses a date-based timetable switch.

Stop times are generated from the same segment costs `/trip` uses, so the feed
and the API can never disagree about a ride. Only operational lines are
exported: a GTFS feed asserts that service runs, so shipping an unbuilt line
would route riders onto trains that do not exist. Line 2 carries weekday trips
only, since it does not run on public holidays. Persian names are the feed's own
(`agency_lang=fa`), with English in `translations.txt`.

---

## Development

```bash
cd v2
go build ./...            # compile
go vet ./...              # vet
go test ./...             # tests
swag init -g cmd/main.go  # regenerate Swagger after changing handler annotations
```

`swag` comes from `github.com/swaggo/swag/cmd/swag@latest`.

### Changing metro or bus data

All data is static JSON in `v2/internal/configs/` — edit the file, no migration.
`store.Build()` validates the datasets at startup and **aborts** on a duplicate or
empty station ID, a `line_id` that disagrees with its file, non-contiguous `order`
values, or an unresolvable interchange reference. A bad edit fails loudly at boot
rather than producing a silently unroutable network.

### Layout

```
v2/
  cmd/main.go          startup, Swagger host/scheme, graceful shutdown
  internal/
    configs/           embedded JSON datasets + env loading
    store/             immutable indexes and the weighted station graph
    services/          trip planning (Dijkstra), schedules, search, geo, OSM, Overpass
    handlers/          request validation, error shapes
    routes/            route table
    middleware/        recover, request id, CORS, logging, compression, cache, rate limit
  docs/                generated Swagger output — do not edit by hand
```

---

## Licence

Station geometry and OSM-derived fields are open data under
[ODbL](https://opendatacommons.org/licenses/odbl/) via OpenStreetMap.
