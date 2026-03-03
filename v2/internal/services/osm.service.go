package services

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"shirazMetro/internal/configs"
)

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
	return &StationService{
		client: &http.Client{},
	}
}

func (s *StationService) FetchStations() ([]NominatimSubwayEntrance, error) {
	searchParmas := "/search?format=json&addressdetails=1&extratags=1&limit=200&bounded=1&viewbox=52.30,29.85,52.70,29.45&amenity=station"
	url := configs.Env.APIBaseURL + searchParmas
	
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	
	req.Header.Set("Accept-Language", "en")
	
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
		if (s.ExtraTags.Subway == "yes" && strings.Contains(strings.ToLower(s.ExtraTags.Station), "subway")) || s.ExtraTags.LightRail == "yes" {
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
	// Simple bubble sort based on apiStations order
	for i := 0; i < len(stations)-1; i++ {
		for j := 0; j < len(stations)-i-1; j++ {
			indexA := findIndex(stations[j].Name, apiStations)
			indexB := findIndex(stations[j+1].Name, apiStations)
			if indexA > indexB {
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