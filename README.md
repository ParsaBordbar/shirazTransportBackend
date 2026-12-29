# Shiraz Transport API

Open REST API for public transport in Shiraz (Iran) — metro lines, stations, schedules, fares and trip planning, city bus routes and stops, intercity passenger terminals and railway station, GeoJSON, GTFS and OpenStreetMap data.

No API key. No database. No auth. Every endpoint is a public `GET`.

| | |
|---|---|
| Live API | **https://api.shiraz-transport.ir/api/v2** · [health](https://api.shiraz-transport.ir/api/v2/health) |
| Swagger docs | https://api.shiraz-transport.ir/swagger/ |
| Web app | https://shiraz-transport.ir · mirror https://gh.shiraz-transport.ir |
| Web app source | [ParsaBordbar/shirazMetroClient](https://github.com/ParsaBordbar/shirazMetroClient) |

> **Using this code in your project?** Please do — and credit the people who built it.
> The licence requires a visible "Built on Shiraz Transport API" attribution naming its
> contributors and linking back here. See [Licence](#licence). Just calling the public
> API from your app? A credit and link are warmly appreciated.

The active code lives in `shiraz-transport-api/` (formerly `v2/`). `v1/` is an earlier iteration, kept for reference. The original JavaScript backend this project grew out of lives at [ParsaBordbar/ShirazMetro_api](https://github.com/ParsaBordbar/ShirazMetro_api) (legacy, unmaintained).

---

## Quick start

```bash
cd shiraz-transport-api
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
docker build -t shiraz-transport-api .
docker run -p 8080:8080 -e OSM_URL=https://nominatim.openstreetmap.org shiraz-transport-api
```

---

## Deploying to a VPS

Production: **https://api.shiraz-transport.ir** (Cloudflare → nginx → `127.0.0.1:8080`).
The nginx site is `deploy/nginx/shiraz-metro-api`; its header has the first-install
steps, including issuing the certificate. Clients: `https://shiraz-transport.ir` and
the GitHub Pages mirror `https://gh.shiraz-transport.ir`.

The server deploys itself on `git pull`. A hook in `deploy/hooks/` runs
`deploy/server.sh deploy`, which tests, builds, restarts the app under `nohup`
and checks `/api/v2/health`. No systemd, no sudo, nothing outside the clone:
the binary, pid file and log live in `run/` at the repo root.

### One-time server setup

```bash
sudo apt install -y git curl ca-certificates
# Go at the go.mod version or newer, from https://go.dev/dl/ into /usr/local/go

git clone git@github.com:ParsaBordbar/shirazTransportBackend.git ~/apps/shirazMetroBackend
cd ~/apps/shirazMetroBackend
cp shiraz-transport-api/.env.example shiraz-transport-api/.env   # set OSM_URL etc.
chmod 600 shiraz-transport-api/.env

git config core.hooksPath deploy/hooks
git config deploy.target local
./deploy/server.sh deploy        # first build and start
```

`vendor/` is committed and the build runs with `GOPROXY=off`, so the server
needs no route to `proxy.golang.org`; it fails fast instead of hanging at
`go: downloading`.

The binary embeds the timezone database, so the city's clock is right even on a
host without `tzdata`.

### Every deploy after that

```bash
cd ~/apps/shirazMetroBackend && git pull
```

A pull that changes `shiraz-transport-api/` (or `deploy/server.sh`) runs
`go test ./...`, builds, stops the old process (it drains for up to 10s),
starts the new one and polls `/api/v2/health`. **If the health check fails it
prints the last log lines and puts the previous binary back**, so a bad build
costs seconds of downtime rather than an outage that lasts until you notice. A
pull that touches nothing the app is built from does nothing.

Gating on the tests is not ceremony: `store.Build()` validates the dataset
invariants and *aborts startup* on a bad station JSON. Catching that before the
restart beats catching it as a dead process.

### Running it

```bash
./deploy/server.sh status     # pid and whether /health answers
./deploy/server.sh logs       # follow run/app.log
./deploy/server.sh restart    # e.g. after editing .env
./deploy/server.sh stop
./deploy/server.sh start
```

`nohup` does not bring the app back after a reboot or a crash. For reboots add
one line with `crontab -e`:

```
@reboot cd ~/apps/shirazMetroBackend && ./deploy/server.sh start
```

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

With that in place set `TRUSTED_PROXIES=127.0.0.1` in `shiraz-transport-api/.env`
and run `./deploy/server.sh restart`. `X-Forwarded-Proto` is what pins Swagger's
"Try it out" to `https`, so leaving it out makes the docs fire blocked
mixed-content requests on an HTTPS site.

---

## Wiring up a frontend

The full client walkthrough, including the route-history token flow, is in [FRONTEND.md](FRONTEND.md).

CORS is open. The default `CORS_ORIGINS=*` allows every origin, and **localhost is
allowed on any port even when `CORS_ORIGINS` is pinned to a production domain** —
so a deployed instance stays usable from a local dev server.

```js
const API = "http://localhost:8080/api/v2";

const res  = await fetch(`${API}/trip?origin=L1-01&dest=L2-05`);
const plan = await res.json();
```

Details worth knowing:

- **Allowed methods** — `GET`, `HEAD`, `OPTIONS` everywhere; `POST` and `DELETE` on `/history` only. Preflight is cached 12h.
- **Request headers** — `Origin`, `Content-Type`, `Accept`, `X-Requested-With`, `Authorization`, `X-History-Token` all pass preflight.
- **Readable response headers** — `X-Request-Id`, `Retry-After`, `ETag`, `Content-Length`. Log `X-Request-Id` in the UI and it will match the server log line for the same request.
- **Rate limit** — 120 req/min per IP by default, `429` with `{"code":"rate_limited"}` when exceeded. A hot-reloading UI that fans out across many endpoints can trip it; set `RATE_LIMIT=0` in `.env` while developing.
- **Caching** — static datasets carry `Cache-Control: public, max-age=3600` plus an `ETag`, so a repeat fetch returns `304`. Live endpoints (health, OSM, nearby, next departures) use `max-age=300`.
- **Errors** — every failure is the same shape, so one handler covers all of them:

  ```json
  { "error": "station not found: NOPE", "code": "not_found", "details": "" }
  ```

  Codes: `bad_request` (400), `unauthorized` (401, history only), `not_found` (404), `method_not_allowed` (405), `rate_limited` (429), `upstream_failed` (502), `unavailable` (503).

---

## Environment

Read from `shiraz-transport-api/.env` or real environment variables.

| Variable       | Required | Default        | Description |
|----------------|----------|----------------|-------------|
| `OSM_URL`      | **Yes**  | —              | Nominatim base URL. Server exits at startup without it. |
| `CITY`         | No       | `shiraz`       | City pack to serve. See [Adding a city](ADDING_A_CITY.md). |
| `PORT`         | No       | `8080`         | Listening port. |
| `PUBLIC_HOST`  | No       | request `Host` | Host Swagger "Try it out" targets. Set only behind a proxy that rewrites `Host`. |
| `RATE_LIMIT`   | No       | `120`          | Requests per minute per client IP. `0` disables. |
| `CORS_ORIGINS` | No       | `*`            | Comma-separated allow-list. localhost is always allowed on top of it. |
| `RATE_LIMIT_HEAVY` | No   | `RATE_LIMIT`/4 | Tighter per-IP budget for the costly endpoints (`/trip`, search, nearby, `*/geojson`, `/osm/*`, `/schedules/calculate`, `/history`, `/swagger`). `0` disables. |
| `MAX_CONCURRENT` | No     | `256`          | Requests in flight process-wide; excess gets `503` instead of queueing. `0` disables. |
| `MAX_QUERY_BYTES` | No    | `1024`         | Longest accepted query string; longer gets `414`. `0` disables. |
| `TRUSTED_PROXIES` | No    | —              | IPs/CIDRs whose `X-Forwarded-For` is believed; `*` trusts any peer. Unset ignores the header. See [Reverse proxy](#reverse-proxy-and-trusted_proxies). |
| `CALANDER_API` | No       | —              | Iranian public-holiday calendar base URL (`https://hmarzban.github.io/pipe2time.ir`). Unset means every day runs the weekday timetable. |
| `REDIS_URL`    | No       | —              | Turns on [route history](#route-history) (`redis://[:password@]host:6379/0`). Unset means no history and nothing is ever written anywhere. |
| `HISTORY_SECRET` | No     | auto           | Signing key for history tokens. Unset means one is generated on first start and kept in Redis, so tokens survive restarts. |
| `HISTORY_MAX_ENTRIES` | No | `50`         | Trips remembered per token. |
| `HISTORY_TTL_DAYS` | No   | `90`           | Days of silence before a token's history is forgotten. |

---

## Lines 3 and 4

Both are under construction and shipped with `status: under_construction`. Line 3 (8 stations, میرزای شیرازی → راه‌آهن along بلوار دکتر حسابی, expected 2028) and Line 4 phase 1 (8 stations, رازی → استقلال, construction started October 2025) appear in `/lines`, `/lines/:id/stations`, `/stations/all`, `/stations/:id` and search, so a client can show them on a map or as "coming soon". They are excluded from `/trip`, nearby search, coordinate journeys and the GTFS feed, and a station that has no published coordinates yet omits `lat`/`lon`. Station names follow the Persian Wikipedia line articles, coordinates come from OpenStreetMap construction nodes where they exist (`osm_node_id`) and from the matching bus stop otherwise (marked approximate in `landmarks`).

## Intercity terminals

Shiraz's two intercity passenger terminals are first-class records: **پایانه مدرس** (`TM-01`, Modarres, north-east of the city near کاوه station) and **پایانه کاراندیش** (`TM-02`, Karandish, near ولی عصر station). Each record carries its Persian and English names, the spellings riders use (`ترمینال`, `پایانه`, `شهید` honorifics), coordinates from the OpenStreetMap `amenity=bus_station` feature (`osm_type`/`osm_id`) and, where one exists, the city bus stop standing there (`bus_stop_ids`) with the bus routes calling at it (`bus_routes`). `/terminals/search` folds Persian character variants like the other search endpoints; `/terminals/nearby` ranks by distance; `/terminals/geojson` returns styled points for a map.

```bash
curl 'http://localhost:8080/api/v2/terminals'
curl 'http://localhost:8080/api/v2/terminals/search?q=ترمینال%20کاراندیش'
curl 'http://localhost:8080/api/v2/terminals/TM-01'
```

## Railway station

Shiraz's mainline passenger station is **ایستگاه راه‌آهن شیراز** (`RS-01`, Shiraz Railway Station), the national-rail terminus in the north-west of the city. The record carries its Persian and English names, aliases (`راه‌آهن`, `راه آهن`, `ایستگاه قطار`, `Shiraz Train Station`), coordinates from the OpenStreetMap `railway=station` node (`osm_type`/`osm_id`, with `wikidata`/`wikipedia`), and `metro_station_id` linking it to the planned Line 3 metro station **راه‌آهن** (`L3-08`, under construction). Its `bus_stop_ids` and derived `bus_routes` are empty until a city bus stop is verified at the station; the operator's published table has no stop named for it. Metro and light-rail stations remain under `/lines` and `/stations`.

```bash
curl 'http://localhost:8080/api/v2/rail/stations'
curl 'http://localhost:8080/api/v2/rail/stations/search?q=راه‌آهن'
curl 'http://localhost:8080/api/v2/rail/stations/RS-01'
```

## Endpoints

Base path `/api/v2`.

| Route | Description |
|-------|-------------|
| `GET /health` | Liveness + dataset/cache readiness |
| `GET /info` | Network-wide metadata |
| `GET /stats` | Counts, per-line stats, bounding box |
| `GET /lines` | All lines |
| `GET /lines/:lineId` | Single line (`line1` … `line4`; `status` tells open from under construction) |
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
| `GET /stations/:stationId/bus` | Bus stops serving a metro station: hand-verified ones, then located stops within 400 m with walking distance, plus the routes calling there |
| `GET /interchanges` | All interchange stations |
| `GET /fares` | Fare types and prices |
| `GET /fares/:fareId` | Single fare |
| `GET /trip` | Trip plan. Station IDs (`origin`/`dest`) or coordinates (`from_lat`/`from_lon`, `to_lat`/`to_lon`), `?wheelchair=`, `?depart_at=HH:MM` |
| `GET /bus/routes` | All city bus routes (number, ends, stop count). `?stop=BS-042` or `?stop=<name>` — only routes calling at that bus stop |
| `GET /bus/routes/:routeId` | One bus route with its ordered stop list; each call carries a `stop_id` |
| `GET /bus/stops` | Every bus stop with the routes serving it (`?limit=`) |
| `GET /bus/stops/search?q=` | Ranked stop search, Persian folding (`?limit=`) |
| `GET /bus/stops/nearby?lat=&lon=` | Nearest located bus stops (`?radius=` metres, `?limit=`) |
| `GET /bus/stops/:stopId` | One bus stop (`BS-042`): aliases, routes, coordinates, metro station if it stands at one |
| `GET /bus/geojson` | Bus network as GeoJSON: OSM route polylines + located stops |
| `GET /bus/routes/:routeId/geojson` | One bus route's polylines and stops as GeoJSON |
| `GET /bus/connections` | Every metro station with the bus stops and routes at it |
| `GET /bus/trip?from=&to=` | Bus itinerary between two bus stops (ID or name): fewest changes, then fewest stops |
| `GET /terminals` | Every intercity passenger terminal with aliases, OSM source, bus stops and bus routes (`?limit=`) |
| `GET /terminals/search?q=` | Ranked terminal search, Persian folding (`?limit=`) |
| `GET /terminals/nearby?lat=&lon=` | Nearest terminals (`?radius=` metres, `?limit=`) |
| `GET /terminals/:terminalId` | One terminal (`TM-01`, `TM-02`) with its bus routes |
| `GET /terminals/geojson` | Terminals as GeoJSON points |
| `GET /rail/stations` | Every mainline railway station with aliases, OSM source, metro link, bus stops and bus routes (`?limit=`) |
| `GET /rail/stations/search?q=` | Ranked railway station search, Persian folding (`?limit=`) |
| `GET /rail/stations/nearby?lat=&lon=` | Nearest railway stations (`?radius=` metres, `?limit=`) |
| `GET /rail/stations/:stationId` | One railway station (`RS-01`) with its metro station link and bus routes |
| `GET /rail/stations/geojson` | Railway stations as GeoJSON points |
| `POST /history/token` | Anonymous history token — no account, no password |
| `GET /history` | Your remembered trips, newest first (`?limit=`) |
| `POST /history` | Remember a trip (`{mode, origin, dest, wheelchair?}`) |
| `GET /history/frequent` | Your most-used routes (`?limit=`) |
| `DELETE /history` | Forget everything |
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

Station IDs follow `L1-01` (line 1) and `L2-05` (line 2); terminal IDs follow `TM-01`, and railway station IDs follow `RS-01`.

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
  "total_stops": 12,
  "transfers": 1,
  "steps": [
    {
      "line": "line1",
      "kind": "ride",
      "from": "L1-01", "from_name": "Shahid Dastgheib",
      "from_name_fa": "شهید دستغیب",
      "to": "L1-12",   "to_name": "Imam Hussein",
      "to_name_fa": "امام حسین",
      "stops": 11, "minutes": 22, "distance_km": 10.53,
      "direction": "toward Ehsan", "direction_fa": "به سمت احسان",
      "line_name": "Line 1", "line_name_fa": "خط ۱",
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

`depart_at=HH:MM` (omit the value for "now", in the city's timezone) adds a `schedule`
block with the first train after you reach each platform. The timetable comes from
the holiday calendar for that date; pass `date=YYYY-MM-DD` to ask about another day
or `holiday=true|false` to force one:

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

The bus network ships in the same binary as the metro: 75 routes over ~690
stops. 66 routes are transcribed from the operator's published route table,
which lists stop *sequences* only — no coordinates, no timetable — and 9 more
(10, 28, 51, 97, 111, 114, 117, 124, 199) exist only in OpenStreetMap, where
Shiraz's bus network has been mapped as `route=bus` relations. Coordinates and
route geometry come from that OSM data, so the bus endpoints answer "which
bus, from where, changing where, and where on the map", never "when".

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

# intercity terminals
curl 'http://localhost:8080/api/v2/terminals'
curl 'http://localhost:8080/api/v2/terminals/TM-02'

# mainline railway station
curl 'http://localhost:8080/api/v2/rail/stations'
curl 'http://localhost:8080/api/v2/rail/stations/RS-01'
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

#### Where the stops are

The operator's table has no coordinates, so each stop was matched to the
OpenStreetMap bus stops of the same route. `coord_match` on a stop says how:

- `name` — an OSM stop with the same name (after Persian folding) sits on the
  route; `osm_node_id` is that node and the position is exact.
- `order` — no name matched, but the stop sits between two named matches in
  the sequence, so it was placed at the OSM stop in the corresponding position
  (or, when OSM has fewer stops there, interpolated along the route's
  polyline). Right road, roughly the right spot.

Roughly 60% of stops are located; the rest have no `lat`/`lon` and never
appear in `/bus/stops/nearby` or the GeoJSON. Every located stop was checked
to lie within 150 m of its route's OSM polyline, which is what rejected the
table's generic names (ایستگاه اول, درمانگاه, مسجد) — one record in the table
that is really several different physical stops. Routes carry `length_km` and
`osm_relation_ids` when OSM maps them; `/bus/trip` legs carry a straight-line
`distance_km` when every stop on the leg is located.

```bash
# stops within 400 m of a point, nearest first
curl 'http://localhost:8080/api/v2/bus/stops/nearby?lat=29.6183&lon=52.5152&radius=400'

# the whole bus network for a map, or one route
curl 'http://localhost:8080/api/v2/bus/geojson'
curl 'http://localhost:8080/api/v2/bus/routes/70/geojson'
```

The matcher is `shiraz-transport-api/tools/osm_bus_match.py`; rerun it against
a fresh Overpass download to pick up OSM edits.

Which stops stand at a metro station is a hand-verified `metro_station_id` on
the stop record, not a name match: the downtown terminal پایانه شهید دستغیب is
near Shahcheragh, nowhere near the airport station of the same name, and a bare
street name like بلوار رحمت says nothing about where on the boulevard the stop
is. `store.Build()` refuses a route that references an unknown `stop_id` or a
spelling the stop does not answer to, two stops whose names fold together, and
a link to an unknown metro station.

### Route history

Riders can keep a "recent trips" list without creating an account. There is
no username, password, email or phone: the client asks for a **token** once,
stores it (localStorage, the app's keychain) and sends it with every history
call. The token *is* the identity. Lose it and the history is gone; ask for a
new one and you start empty. This needs `REDIS_URL`; without it every history
route answers `503` and the rest of the API is unaffected.

```bash
# 1. once per device
TOKEN=$(curl -s -X POST http://localhost:8080/api/v2/history/token | jq -r .token)

# 2. after planning a trip, remember it (metro: station IDs; bus: stop IDs or names)
curl -s -X POST http://localhost:8080/api/v2/history \
  -H "X-History-Token: $TOKEN" -H 'Content-Type: application/json' \
  -d '{"mode":"metro","origin":"L1-01","dest":"L2-05"}'
curl -s -X POST http://localhost:8080/api/v2/history \
  -H "X-History-Token: $TOKEN" -H 'Content-Type: application/json' \
  -d '{"mode":"bus","origin":"BS-001","dest":"شهرک گلستان"}'

# 3. show "recent" and "usual" trips
curl -s http://localhost:8080/api/v2/history -H "X-History-Token: $TOKEN"
curl -s http://localhost:8080/api/v2/history/frequent -H "X-History-Token: $TOKEN"

# 4. the privacy button
curl -s -X DELETE http://localhost:8080/api/v2/history -H "X-History-Token: $TOKEN"
```

`Authorization: Bearer <token>` works too. Names in the responses are looked
up from the current dataset each time, so only IDs are ever stored.

What the server keeps, per token: up to `HISTORY_MAX_ENTRIES` records of
`{mode, origin id, destination id, wheelchair, timestamp}`, dropped after
`HISTORY_TTL_DAYS` without a read or a write. No IP address, no user agent, no
coordinates. Re-recording the same trip refreshes its timestamp rather than
adding a copy, so a daily commute takes one slot, not fifty.

How the token works: 16 random bytes plus an HMAC-SHA256 tag under a server
secret. The server stores nothing when it issues one — the tag is how it
later recognises its own tokens — so a Redis key exists only for tokens that
actually recorded something, and a made-up token can never allocate one. The
secret is generated on first start and kept in Redis, so restarts and
redeploys keep every issued token valid; set `HISTORY_SECRET` if you would
rather manage it yourself.

Redis needs nothing special. Any Redis 6+ (or a compatible server such as
Valkey or KeyDB) with the default configuration works; every key carries a
TTL, so `maxmemory-policy volatile-lru` is the sensible eviction policy if
you cap its memory.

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
cd shiraz-transport-api
go build ./...            # compile
go vet ./...              # vet
go test ./...             # tests
swag init -g cmd/main.go  # regenerate Swagger after changing handler annotations
```

`swag` comes from `github.com/swaggo/swag/cmd/swag@latest`.

### Changing metro or bus data

All data is static JSON in `shiraz-transport-api/internal/configs/cities/<city>/` — edit the file, no migration.
Bus geometry (`busGeometry.json`) and stop coordinates are generated from
OpenStreetMap by `tools/osm_bus_match.py`; edit the operator data by hand and
regenerate the rest.
The datasets are validated at startup, which **aborts** on a duplicate or
empty station ID, a `line_id` that disagrees with its file, non-contiguous `order`
values, an unresolvable interchange reference, a timetable naming a station not on
its line, or a station outside the city's bounds. A bad edit fails loudly at boot
rather than producing a silently unroutable network.

### Adding a city

A new city is a directory of JSON and no Go code; one process serves one city,
chosen by `CITY`. See [ADDING_A_CITY.md](ADDING_A_CITY.md).

### Layout

```
shiraz-transport-api/
  cmd/main.go          startup, Swagger host/scheme, graceful shutdown
  internal/
    configs/           env loading and the embedded city packs (cities/<id>/)
    citytest/          serves a synthetic city through the real routes
    store/             immutable indexes and the weighted station graph
    services/          trip planning (Dijkstra), schedules, search, geo, OSM, Overpass
    handlers/          request validation, error shapes
    models/            response and dataset types
    routes/            route table
    middleware/        recover, request id, CORS, logging, compression, cache, rate limit
    utils/             Persian folding, Jalali calendar, haversine
  tools/               regenerates a pack's bus files from OpenStreetMap
  docs/                generated Swagger output — do not edit by hand
```

---

## Team

Built and maintained by [Parsa Bordbar](https://github.com/ParsaBordbar) and the
[Shiraz Transport API contributors](https://github.com/ParsaBordbar/shirazMetroBackend/graphs/contributors),
alongside the [Shiraz Transport client team](https://github.com/ParsaBordbar/shirazMetroClient#team).

## Licence

Code: [GNU GPL v3](LICENSE) with one additional term under GPL section 7(b):
anything built on this code, including a service that runs it, must keep a
visible attribution to **Shiraz Transport API**, credit its
[contributors](https://github.com/ParsaBordbar/shirazMetroBackend/graphs/contributors)
and link to this repository in its documentation or about page, and must keep
the copyright and author notices in the source intact:

```
Built on Shiraz Transport API
by Parsa Bordbar and the Shiraz Transport API contributors
https://github.com/ParsaBordbar/shirazMetroBackend
```

Otherwise it is plain GPL-3.0: you may use, change and redistribute it, and
redistributed changes must be released under the same licence with source.

Data: station geometry and OSM-derived fields are open data under
[ODbL](https://opendatacommons.org/licenses/odbl/) via OpenStreetMap.
Timetables, fares and bus route listings are transcribed from the operators'
public publications.
