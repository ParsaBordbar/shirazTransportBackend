# Frontend guide

Everything you need to talk to the Shiraz Transport API from a browser or mobile app.

## Base URL and setup

```js
const API = "https://<your-host>/api/v2";   // local: http://localhost:8080/api/v2
```

- **No API key.** Every endpoint is public. Only `/history/*` needs a token, and you mint that yourself (see below).
- **CORS is open.** `localhost` on any port always works, even against production.
- **JSON everywhere.** Every response is JSON except `/gtfs.zip`.
- **Persian input is fine.** Send names as typed; the server folds ی/ي, ک/ك, spaces and ZWNJ. URL-encode query strings (`encodeURIComponent`).
- **Swagger UI** at `/swagger/` on any deployment. Use the **Authorize** button with your history token to try the `/history` routes there.

## Errors

One shape for every failure:

```json
{ "error": "station not found: NOPE", "code": "not_found", "details": "" }
```

| HTTP | `code` | When |
|---|---|---|
| 400 | `bad_request` | Bad or missing parameter, ambiguous bus stop name (candidates are in `error`) |
| 401 | `unauthorized` | Missing or invalid history token |
| 404 | `not_found` | Unknown station, stop, route, fare, terminal, railway station |
| 405 | `method_not_allowed` | Anything but GET outside `/history` |
| 414 | `query_too_long` | Query string over 1 KB |
| 429 | `rate_limited` | Per-IP budget spent. Honour `Retry-After` |
| 502 | `upstream_failed` | Nominatim / Overpass failed |
| 503 | `unavailable` / `overloaded` | History Redis not reachable / server shedding load |

Rate limit is 120 requests per minute per IP by default, with a tighter budget for the expensive routes (`/trip`, `/*/geojson`, `/stations/search`, `/stations/nearby`, `/bus/stops/search`, `/bus/stops/nearby`, `/terminals/search`, `/terminals/nearby`, `/rail/stations/search`, `/rail/stations/nearby`, `/history`). Debounce search inputs.

## Caching

Static data (`/lines`, `/stations/*`, `/fares`, `/terminals`, `/rail/stations/*`, `/trip` without `depart_at`) comes with `Cache-Control: public, max-age=3600` and an `ETag`. The browser handles `304` for you. Live data (`/health`, `/schedules/next`, `/stations/nearby`) uses `max-age=300`. `/history/*` is always `private, no-store`.

## Metro

```js
// All stations, optionally filtered
await fetch(`${API}/stations/all?line=line1&wheelchair=yes`);

// Search as the user types (debounce ~250 ms)
await fetch(`${API}/stations/search?q=${encodeURIComponent(q)}&limit=8`);

// Nearest stations to a GPS fix
await fetch(`${API}/stations/nearby?lat=29.61&lon=52.53&radius=1500&limit=5`);

// Plan a trip between two station IDs
const plan = await (await fetch(`${API}/trip?origin=L1-01&dest=L2-05`)).json();
```

`/trip` accepts station IDs (`origin`, `dest`) **or** coordinates (`from_lat`, `from_lon`, `to_lat`, `to_lon`), mixable. Add `wheelchair=true` for a step-free route and `depart_at=HH:MM` to get boarding and arrival times.

Key fields on the plan:

```json
{
  "origin": "L1-01", "destination": "L2-05",
  "origin_name": "Shahid Dastgheib", "origin_name_fa": "شهید دستغیب",
  "total_minutes": 31, "ride_minutes": 26, "transfer_minutes": 5,
  "transfers": 1, "total_stops": 12, "distance_km": 14.2,
  "step_free_accessible": true,
  "fare": { "name": "...", "price_toman": 15000 },
  "steps": [
    { "kind": "ride", "line": "line1", "line_color": "#...", "from": "L1-01", "to": "L1-10", "stops": 9, "minutes": 18, "station_ids": ["L1-01", "..."] },
    { "kind": "transfer", "minutes": 5 },
    { "kind": "ride", "line": "line2", "from": "L2-06", "to": "L2-05", "stops": 1, "minutes": 4, "direction": "toward Ghahremanan", "direction_fa": "به سمت قهرمانان" }
  ]
}
```

Every name in a plan comes in English and Persian: `origin_name`/`origin_name_fa`, `destination_name`/`destination_name_fa`, and per step `from_name`/`from_name_fa`, `to_name`/`to_name_fa`, `line_name`/`line_name_fa`, `direction`/`direction_fa`.

Station IDs look like `L1-01`, `L2-05`, `L3-08`, `L4-08`. Every station and line carries `status`: `operational` or `under_construction`. Lines 3 and 4 are unbuilt, and so are six Line 2 stations (شکوفه, دولت, رحمت, ۱۵ خرداد, آزادی, اطلسی): list them, draw them, but do not offer them in trip planning; `/trip` refuses their IDs with a `400` saying `not open yet`, and they never appear in nearby results. An unopened station may have no `lat`/`lon` yet. Timetables: `/lines/:lineId/schedule`, `/schedules/next?station=L1-01`, `/schedules/calculate?origin=L1-01&dest=L1-10`. Holidays are resolved server-side; `/calendar/service?date=YYYY-MM-DD` tells you which timetable runs and whether a line is closed that day.

## Bus

Bus stops have IDs like `BS-042`. Inputs accept an ID **or** a stop name. An ambiguous name gives a `400` whose `error` text lists the candidate IDs and names, so show them and let the user pick.

```js
await fetch(`${API}/bus/stops/search?q=${encodeURIComponent(q)}&limit=8`);
await fetch(`${API}/bus/stops/nearby?lat=29.61&lon=52.53&radius=800&limit=5`);
await fetch(`${API}/bus/routes?stop=BS-042`);                 // routes calling at a stop
await fetch(`${API}/bus/routes/16`);                          // ordered stop list
const trip = await (await fetch(`${API}/bus/trip?from=BS-001&to=${encodeURIComponent("شهرک گلستان")}`)).json();
```

Bus trips have **no times** (the operator publishes no timetable). The planner minimises changes first, then stops:

```json
{
  "from": { "id": "BS-001", "name": "پایانه شهید دستغیب" },
  "to":   { "id": "BS-379", "name": "شهرک گلستان" },
  "transfers": 1,
  "legs": [
    { "route_id": "96", "route_name": "...", "stops": [ { "id": "BS-001", "name": "...", "lat": 29.61, "lon": 52.54 }, "..." ] },
    { "route_id": "60", "route_name": "...", "stops": [ "..." ] }
  ]
}
```

Only about 60% of stops have coordinates. A stop without `lat`/`lon` is unlocated: skip it on the map, still list it. `distance_km` is present only when every stop on the leg is located.

Metro ↔ bus: `/stations/:stationId/bus` gives the bus stops serving a metro station and the routes calling there. Each stop has `link`: `verified` (known to stand at the station) or `nearby` (within `radius_meters`, 400 m, with `distance_meters` and `walking_minutes`). `/bus/connections` gives that for every station at once.

## Intercity terminals

پایانه مدرس (`TM-01`) and پایانه کاراندیش (`TM-02`) are the city's intercity bus terminals. Each carries its Persian and English names, aliases (ترمینال/پایانه spellings), coordinates, `osm_type`/`osm_id`, the city bus stops standing there (`bus_stop_ids`) and the bus routes calling at those stops (`bus_routes`).

```js
await fetch(`${API}/terminals`);
await fetch(`${API}/terminals/search?q=${encodeURIComponent(q)}&limit=8`);
await fetch(`${API}/terminals/nearby?lat=29.61&lon=52.56&radius=2000&limit=5`);
await fetch(`${API}/terminals/TM-01`);
```

Search accepts IDs, exact names and aliases, or partials with Persian folding (so `ترمينال` and `ترمینال` both match). Nearby answers carry distance, walking time, bearing and compass direction, like stations.

## Railway

Shiraz's mainline railway station is **ایستگاه راه‌آهن شیراز** (`RS-01`, Shiraz Railway Station). It carries its Persian and English names, aliases (`راه‌آهن`, `راه آهن`, `ایستگاه قطار`, `Shiraz Train Station`), coordinates, OpenStreetMap reference (`osm_type`/`osm_id`) and encyclopedia links (`wikidata`/`wikipedia`), plus `metro_station_id` pointing at the planned Line 3 metro station راه‌آهن (`L3-08`, under construction). Linked city bus stops and routes (`bus_stop_ids`, `bus_routes`) are empty unless a stop is verified at the station. Metro and light-rail stations are still served by `/stations/*`.

```js
await fetch(`${API}/rail/stations`);
await fetch(`${API}/rail/stations/search?q=${encodeURIComponent(q)}&limit=8`);
await fetch(`${API}/rail/stations/nearby?lat=29.764&lon=52.431&radius=2000&limit=5`);
await fetch(`${API}/rail/stations/RS-01`);
```

Search folds Persian variants (`راه‌آهن` and `راه آهن` are the same query) and accepts IDs, names, English names and aliases. Nearby answers carry distance, walking time, bearing and compass direction, like stations.

## Map layers

Ready-made GeoJSON `FeatureCollection`s, styled with simplestyle properties (`stroke`, `marker-color`), so Leaflet or MapLibre can render them directly:

| Endpoint | Content |
|---|---|
| `/geojson` | Whole metro network |
| `/lines/:lineId/geojson` | One metro line |
| `/stations/geojson` | Metro stations as points |
| `/bus/geojson` | All bus routes (one line per direction) + located stops |
| `/bus/routes/:routeId/geojson` | One bus route + its stops |
| `/terminals/geojson` | Intercity terminals as points |
| `/rail/stations/geojson` | Mainline railway stations as points |

Coordinates are `[lon, lat]` per the GeoJSON spec. Feature `properties.kind` is `bus_route` or `bus_stop` on the bus layers, `terminal` on the terminals layer, and `railway_station` on the railway layer.

## Route history (recent and usual trips)

Lets a user keep a "recent trips" list with **no account**. The client mints a token once, stores it, and sends it with every history call. The token is the identity: lose it and the history is gone.

Only available when the server has Redis configured. Without it every `/history` route answers `503`, so feature-detect on first use and hide the UI.

### 1. Mint a token once per device

```js
const res = await fetch(`${API}/history/token`, { method: "POST" });
if (res.status === 503) { /* history disabled on this server, hide the feature */ }
const { token, header, max_entries, idle_expiry_days } = await res.json();
localStorage.setItem("historyToken", token);
```

Minting stores nothing on the server. Never used, it costs nothing.

### 2. Send the token

Either header works:

```js
const auth = { "X-History-Token": localStorage.getItem("historyToken") };
// or: { Authorization: `Bearer ${token}` }
```

### 3. Record a trip after the user plans one

```js
await fetch(`${API}/history`, {
  method: "POST",
  headers: { ...auth, "Content-Type": "application/json" },
  body: JSON.stringify({ mode: "metro", origin: "L1-01", dest: "L2-05", wheelchair: false }),
});
// bus: { mode: "bus", origin: "BS-001", dest: "شهرک گلستان" }  (IDs or names; only IDs are stored)
```

Returns `201` with the entry. Recording the same route again refreshes its timestamp instead of adding a duplicate. A `400` means the body was refused (unknown station, same origin and destination, ambiguous bus name).

### 4. Show recent and usual trips

```js
const recent   = await (await fetch(`${API}/history?limit=10`, { headers: auth })).json();
const frequent = await (await fetch(`${API}/history/frequent?limit=5`, { headers: auth })).json();
```

```json
// GET /history
{ "count": 2, "entries": [
  { "mode": "metro", "origin": { "id": "L1-01", "name": "شهید دستغیب", "name_en": "Shahid Dastgheib" },
    "dest": { "id": "L2-05", "name": "بسیج", "name_en": "Basij" }, "wheelchair": true, "at": "2026-09-21T06:04:44Z" },
  { "mode": "bus", "origin": { "id": "BS-001", "name": "پایانه شهید دستغیب" },
    "dest": { "id": "BS-379", "name": "شهرک گلستان" }, "at": "2026-09-21T06:04:44Z" }
]}

// GET /history/frequent — same entries plus "times", ranked by count then recency
{ "count": 1, "routes": [ { "mode": "metro", "origin": {...}, "dest": {...}, "times": 7, "at": "..." } ] }
```

Names are resolved from the current dataset on every read, so they never go stale. `at` is RFC 3339 UTC.

To replay a history entry, feed the IDs straight back into `/trip?origin=&dest=` or `/bus/trip?from=&to=`.

### 5. Forget everything

```js
await fetch(`${API}/history`, { method: "DELETE", headers: auth });   // 204
```

The token stays valid afterwards; the next recorded trip starts a new list.

### Limits and privacy

- Newest `max_entries` trips are kept (default 50).
- The whole list is deleted after `idle_expiry_days` (default 90) with no read or write. Any call resets the clock.
- The server stores only `{mode, origin id, dest id, wheelchair, timestamp}`. No IP, no user agent, no coordinates.
- A `401` means the token is missing, malformed or was minted by a different server. Mint a new one and start over.
- `/history` responses are `private, no-store`. Do not cache them yourself either.

## Health

`GET /health` is cheap and safe to poll:

```json
{ "status": "ok", "stations": 46, "lines": 4, "bus_routes": 75, "bus_stops": 692, "terminals": 2, "rail_stations": 1, "history": "ok", "..." : "..." }
```

`history` is one of `disabled`, `connecting`, `unreachable`, `ok`. Use it to decide whether to show the history UI without probing `/history/token`.
