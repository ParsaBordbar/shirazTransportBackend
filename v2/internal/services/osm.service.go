package services

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"shirazMetro/internal/configs"
)

const nominatimPath = "/search?format=json&addressdetails=1&extratags=1&limit=200&bounded=1&viewbox=52.30,29.85,52.70,29.45&amenity=station"


type NominatimSubwayEntrance struct {
	Name      string `json:"name"`
	ExtraTags struct {
		Subway    string `json:"subway"`
		Station   string `json:"station"`
		LightRail string `json:"light_rail"`
	} `json:"extratags"`
}

type StationService struct {
	client *http.Client
}

func NewStationService() *StationService {
	return &StationService{client: &http.Client{}}
}

func (s *StationService) FetchStations() ([]NominatimSubwayEntrance, error) {
	url := configs.Env.APIBaseURL + nominatimPath

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Language", "en")
	req.Header.Set("User-Agent", "ShirazMetroAPI/2.0 (https://github.com/ParsaBordbar/shiraz-metro-api)")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request failed: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var results []NominatimSubwayEntrance
	if err := json.Unmarshal(body, &results); err != nil {
		return nil, err
	}
	return results, nil
}

func FilterSubwayStations(stations []NominatimSubwayEntrance) []NominatimSubwayEntrance {
	var filtered []NominatimSubwayEntrance
	for _, s := range stations {
		if (s.ExtraTags.Subway == "yes" && strings.Contains(strings.ToLower(s.ExtraTags.Station), "subway")) ||
			s.ExtraTags.LightRail == "yes" {
			filtered = append(filtered, s)
		}
	}
	return filtered
}

func FilterMatchedStations(stations []NominatimSubwayEntrance, apiStations []string) []NominatimSubwayEntrance {
	var matched []NominatimSubwayEntrance
	for _, s := range stations {
		for _, api := range apiStations {
			if strings.EqualFold(s.Name, api) {
				matched = append(matched, s)
				break
			}
		}
	}
	return matched
}

func SortStations(stations []NominatimSubwayEntrance, apiStations []string) {
	for i := 0; i < len(stations)-1; i++ {
		for j := 0; j < len(stations)-i-1; j++ {
			if findIndex(stations[j].Name, apiStations) > findIndex(stations[j+1].Name, apiStations) {
				stations[j], stations[j+1] = stations[j+1], stations[j]
			}
		}
	}
}

func findIndex(name string, stations []string) int {
	for i, s := range stations {
		if strings.EqualFold(name, s) {
			return i
		}
	}
	return -1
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
	return NominatimCacheStatus{
		Count:     len(osmCache.stations),
		FetchedAt: osmCache.fetchedAt,
		AgeHours:  time.Since(osmCache.fetchedAt).Hours(),
	}
}

func StartNominatimCache() {
	if err := refreshOSMCache(); err != nil {
		log.Printf("nominatim cache: initial fetch failed: %v", err)
	}
	go func() {
		ticker := time.NewTicker(7 * 24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			if err := refreshOSMCache(); err != nil {
				log.Printf("nominatim cache: weekly refresh failed: %v", err)
			}
		}
	}()
}

func refreshOSMCache() error {
	stations, err := fetchFullNominatim()
	if err != nil {
		return err
	}
	osmCache.mu.Lock()
	osmCache.stations = stations
	osmCache.fetchedAt = time.Now()
	osmCache.mu.Unlock()
	log.Printf("nominatim cache: stored %d stations (fetched at %s)", len(stations), osmCache.fetchedAt.Format(time.RFC3339))
	return nil
}

func fetchFullNominatim() ([]NominatimStation, error) {
	url := configs.Env.APIBaseURL + nominatimPath

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Language", "fa,en")
	req.Header.Set("User-Agent", "ShirazMetroAPI/2.0 (https://github.com/ParsaBordbar/shiraz-metro-api)")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("nominatim returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var results []NominatimStation
	if err := json.Unmarshal(body, &results); err != nil {
		return nil, err
	}
	return results, nil
}
