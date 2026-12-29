# Adding a city

A city is a directory of JSON under `shiraz-transport-api/internal/configs/cities/`. Adding one takes no Go code. The binary embeds every pack, and the `CITY` variable picks which one a process serves:

```bash
CITY=isfahan OSM_URL=https://nominatim.openstreetmap.org go run ./cmd/main.go
```

`CITY` defaults to `shiraz`.

**One process serves one city.** Run one instance per city, each on its own domain or port. The URLs stay `/api/v2/...` whichever city is served, so a client points at a different host to change city.

## Layout

```
cities/<id>/
  city.json          required  settings; see below
  network.json       required  public network info, served by /info
  lines.json         required  every line, including ones under construction
  stations/<line>.json  required for every line in lines.json
  schedules/<line>.json optional  no file means the line publishes no timetable
  fares.json         optional  no file means /fares is empty
  busStops.json      optional  no bus files means the /bus routes answer with empty lists
  busRoutes.json     optional
  busGeometry.json   optional
  terminals.json     optional  intercity passenger terminals; no file means /terminals is empty
  railStations.json  optional  mainline railway stations; no file means /rail/stations is empty
```

`cities/shiraz/` is the complete example. `internal/configs/testdata/testville/` is the smallest pack that works, and is a better starting point to copy.

## `city.json`

```json
{
  "id": "isfahan",
  "name": "اصفهان",
  "name_en": "Isfahan",
  "timezone": "Asia/Tehran",
  "language": "fa",
  "calendar": "jalali",
  "bounds": { "min_lat": 32.4, "max_lat": 32.9, "min_lon": 51.4, "max_lon": 51.9 },
  "transfer_minutes": 5,
  "default_segment_minutes": 2
}
```

The values above show the shape. Check them against real sources for your city.

| Field | Meaning |
|---|---|
| `id` | Same as the directory name. Lower-case letters, digits and hyphens. |
| `name`, `name_en` | The city in its own language and in English. `name_en` also names the API in Swagger and logs. |
| `timezone` | IANA zone. Every "now" and service date is taken here. |
| `language` | Language of the `name` fields. Used for the GTFS feed and Nominatim. |
| `calendar` | `jalali` turns on the Jalali views and the Iranian holiday source (`CALANDER_API`). `gregorian` has no holiday source: every day runs the weekday timetable, and `/calendar/month` and `/calendar/year` answer 404. |
| `bounds` | Sanity box. A located station, stop or bus shape outside it stops startup, because it is almost certainly a typo. Keep it generous enough for outlying stops. |
| `osm_bounds` | Optional. The area queried from Overpass and Nominatim, when `bounds` is too wide for that. Defaults to `bounds`. |
| `transfer_minutes` | Cost of changing lines at an interchange. |
| `default_segment_minutes` | Cost of one hop on a line with no `segment_minutes`. |
| `redis_prefix` | Optional. Namespace for route history in Redis. Defaults to `hist:<id>:`, so cities can share a Redis. |

## Lines and stations

Line IDs are free-form; `line1` and `red` both work. The ID is what ties a line to `stations/<id>.json` and `schedules/<id>.json`.

- `status` is `operational` or anything else, such as `under_construction`. Only operational lines enter routing, nearby search and the GTFS feed. Others are still listed and searchable, and their stations may omit coordinates. A station can override its line's status with its own `status`: an unopened station on an open line is ridden through without stopping, so it may sit anywhere in the order, but its line's timetable must not list it.
- `segment_minutes` gives the ride time of each hop in station order, so it has one entry fewer than the line has stations. Leave it out to use `default_segment_minutes`. A hop costs the same both ways.
- `station_count` is optional; when set it must match the station file.
- An interchange sets `interchange: true` and `interchange_with`, listing either station IDs or a line ID.

## Schedules

Timetables are keyed by station **name**, exactly as spelled in the station file. Each direction and service day gives a first and last train per station, and departures are generated every `headway_minutes`. A terminus simply has no entry in the direction it faces. Empty holiday tables mean the line does not run on public holidays.

## Fares

Set `currency` and give each product a `price` in that currency. Iranian packs write `price_irr` and `price_toman` instead, and `price` is taken from `price_irr`.

Products with `trips`, a `period` or `requires_id` are not the price of one journey, so they are never quoted for a trip.

## Buses

`tools/osm_bus_match.py` builds the three bus files from an Overpass download and an operator's stop lists. It was written for Shiraz, so its name fixes and stopwords are Persian. Spelling variants of a stop are folded by `busStopFixes` in `internal/store/bus.go`, which is also Persian-specific, though harmless for other scripts.

## Terminals

`terminals.json` is optional and lists a city's intercity passenger terminals (`TM-01`, `TM-02`, …). Each record needs an `id`, `name` and `lat`/`lon` inside the city's `bounds`; `name_en`, `aliases`, `osm_type`/`osm_id` and `bus_stop_ids` are optional. `aliases` carry the spellings riders use and are folded with Persian character folding plus space stripping, so `ترمینال مدرس` and `ترمينال مدرس` resolve to the same record. `bus_stop_ids` must reference stops in `busStops.json`; the terminal inherits their bus routes as `bus_routes`. `osm_type` (`node`, `way` or `relation`) and `osm_id` must be given together.

## Railway stations

`railStations.json` is optional and lists a city's mainline passenger railway stations (`RS-01`, …). Metro and light-rail stations belong in `stations/<line>.json`; this file is national rail. Each record needs an `id`, `name` and `lat`/`lon` inside the city's `bounds`; `name_en`, `aliases`, `osm_type`/`osm_id`, `wikidata`, `wikipedia`, `metro_station_id` and `bus_stop_ids` are optional. `aliases` fold exactly like terminal spellings, so `راه‌آهن` and `راه آهن` find the same station. `osm_type` (`node`, `way` or `relation`) and `osm_id` must be given together. `metro_station_id`, when set, must name a station in the pack, and `bus_stop_ids` must reference stops in `busStops.json`; the station inherits their bus routes as `bus_routes`. With no file, `/rail/stations` answers with an empty list.

## Check it

```bash
cd shiraz-transport-api
go test ./internal/store/ -run TestEveryShippedCityBuilds
go test ./...
CITY=isfahan go run ./cmd/main.go
```

`TestEveryShippedCityBuilds` picks up every directory in `cities/`, so a new pack is validated without writing a test. The same checks run at startup, and a bad pack stops the process with a message naming the file and the problem.

## What is not supported yet

These are real limits, and each one would surface in a new city:

- **Service past midnight.** A last train earlier than the first is refused at startup, because departures are generated within one day.
- **Weekend timetables.** There are only two service days, `weekday` and `holiday`. Every day of the week runs `weekday` unless the holiday calendar says otherwise.
- **Holidays outside Iran.** The only holiday source is the Jalali-keyed Iranian calendar.
- **Non-metro rail in GTFS.** The GTFS `route_type` is always subway, so a tram or light-rail line would be mislabelled. Mainline railway stations in `railStations.json` are served under `/rail/stations` as reference points and are not routed or exported to GTFS.
- **Several cities in one process.** The store and caches are process-wide. Serving many cities from one process, under something like `/api/v2/{city}/...`, would mean turning them into per-city instances.
