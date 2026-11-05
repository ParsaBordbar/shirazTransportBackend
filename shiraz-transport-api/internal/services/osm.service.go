package services

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"shiraztransport/internal/configs"
)

// nominatimPath asks for the stations inside the city's bounding box.
func nominatimPath() string {
	return "/search?format=json&addressdetails=1&extratags=1&limit=200&bounded=1&viewbox=" +
		configs.City.NominatimViewbox() + "&amenity=station"
}

// maxNominatimBody bounds an upstream answer; limit=200 records is far below it.
const maxNominatimBody = 8 << 20

// NominatimSubwayEntrance is the slim shape of the legacy /stations endpoint.
type NominatimSubwayEntrance struct {
	Name      string `json:"name"`
	ExtraTags struct {
		Subway    string `json:"subway"`
		Station   string `json:"station"`
		LightRail string `json:"light_rail"`
	} `json:"extratags"`
}

type NominatimStation struct {
	PlaceID     int64             `json:"place_id"`
	OsmType     string            `json:"osm_type"`
	OsmID       int64             `json:"osm_id"`
	Lat         string            `json:"lat"`
	Lon         string            `json:"lon"`
	DisplayName string            `json:"display_name"`
	Name        string            `json:"name"`
	AddressType string            `json:"addresstype"`
	Address     map[string]string `json:"address"`
	ExtraTags   map[string]string `json:"extratags"`
}

type NominatimCacheStatus struct {
	Count     int       `json:"count"`
	FetchedAt time.Time `json:"fetched_at"`
	AgeHours  float64   `json:"age_hours"`
}

var osmCache struct {
	mu        sync.RWMutex
	stations  []NominatimStation
	fetchedAt time.Time
}

func GetCachedStations() []NominatimStation {
	osmCache.mu.RLock()
	defer osmCache.mu.RUnlock()
	return osmCache.stations
}

func GetOSMCacheStatus() NominatimCacheStatus {
	osmCache.mu.RLock()
	defer osmCache.mu.RUnlock()
	st := NominatimCacheStatus{Count: len(osmCache.stations), FetchedAt: osmCache.fetchedAt}
	if !osmCache.fetchedAt.IsZero() {
		st.AgeHours = time.Since(osmCache.fetchedAt).Hours()
	}
	return st
}

// SlimCachedStations serves the legacy /stations shape from the cache, or nil
// while it is cold. That endpoint used to call Nominatim on every request, letting
// any client spend this server's share of a public service limited to one request
// per second; the cache holds the same records.
func SlimCachedStations() []NominatimSubwayEntrance {
	cached := GetCachedStations()
	if cached == nil {
		return nil
	}
	out := make([]NominatimSubwayEntrance, len(cached))
	for i, s := range cached {
		out[i].Name = s.Name
		out[i].ExtraTags.Subway = s.ExtraTags["subway"]
		out[i].ExtraTags.Station = s.ExtraTags["station"]
		out[i].ExtraTags.LightRail = s.ExtraTags["light_rail"]
	}
	return out
}

// StartNominatimCache warms the OSM station cache in the background and then
// refreshes it weekly. It returns immediately, so a slow or unreachable mirror
// cannot delay the listener and trip a platform's boot health check.
func StartNominatimCache() {
	keepFresh("nominatim cache", 7*24*time.Hour, refreshOSMCache)
}

func refreshOSMCache() error {
	stations, err := fetchFullNominatim()
	if err != nil {
		return err
	}
	now := time.Now()
	osmCache.mu.Lock()
	osmCache.stations = stations
	osmCache.fetchedAt = now
	osmCache.mu.Unlock()
	log.Printf("nominatim cache: stored %d stations (fetched at %s)", len(stations), now.Format(time.RFC3339))
	return nil
}

func fetchFullNominatim() ([]NominatimStation, error) {
	url := configs.Env.APIBaseURL + nominatimPath()

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Language", configs.City.Language+",en")
	req.Header.Set("User-Agent", userAgent)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("nominatim returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxNominatimBody))
	if err != nil {
		return nil, err
	}

	var results []NominatimStation
	if err := json.Unmarshal(body, &results); err != nil {
		return nil, err
	}
	return results, nil
}
