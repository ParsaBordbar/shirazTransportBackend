package services

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"shirazMetro/internal/models"
)

const shirazBBox = "29.45,52.30,29.85,52.70"

var overpassEndpoints = []string{
	"https://overpass-api.de/api/interpreter",
	"https://maps.mail.ru/osm/tools/overpass/api/interpreter",
	"https://overpass.kumi.systems/api/interpreter",
}

type overpassResponse struct {
	Elements []overpassElement `json:"elements"`
}

type overpassElement struct {
	Type    string            `json:"type"`
	ID      int64             `json:"id"`
	Lat     float64           `json:"lat"`
	Lon     float64           `json:"lon"`
	Tags    map[string]string `json:"tags"`
	Members []overpassMember  `json:"members"`
}

type overpassMember struct {
	Type string `json:"type"`
	Ref  int64  `json:"ref"`
	Role string `json:"role"`
}

type OverpassService struct {
	client *http.Client
}

func NewOverpassService() *OverpassService {
	return &OverpassService{client: &http.Client{}}
}

func (s *OverpassService) query(ql string) (*overpassResponse, error) {
	body := "data=" + url.QueryEscape(ql)
	var lastErr error

	for _, endpoint := range overpassEndpoints {
		resp, err := s.client.Post(endpoint, "application/x-www-form-urlencoded", strings.NewReader(body))
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("overpass %s returned %d", endpoint, resp.StatusCode)
			continue
		}

		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			lastErr = err
			continue
		}

		var result overpassResponse
		if err := json.Unmarshal(raw, &result); err != nil {
			lastErr = err
			continue
		}
		return &result, nil
	}

	return nil, fmt.Errorf("all overpass mirrors failed: %w", lastErr)
}


func (s *OverpassService) FetchMetroStations() ([]models.OverpassStation, error) {
	ql := fmt.Sprintf(`[out:json][timeout:25];
(
  node[railway=station][subway=yes](%s);
  node[public_transport=station][station=subway](%s);
  node[railway=station][station=subway](%s);
);
out body;`, shirazBBox, shirazBBox, shirazBBox)

	resp, err := s.query(ql)
	if err != nil {
		return nil, err
	}

	var stations []models.OverpassStation
	for _, el := range resp.Elements {
		if el.Type != "node" {
			continue
		}
		stations = append(stations, models.OverpassStation{
			OsmID:      el.ID,
			Lat:        el.Lat,
			Lon:        el.Lon,
			Name:       el.Tags["name"],
			NameEn:     el.Tags["name:en"],
			NameFa:     el.Tags["name:fa"],
			Line:       el.Tags["line"],
			Network:    el.Tags["network"],
			Operator:   el.Tags["operator"],
			Wheelchair: el.Tags["wheelchair"],
			Level:      el.Tags["level"],
			Tags:       el.Tags,
		})
	}
	return stations, nil
}


func (s *OverpassService) FetchMetroLines() ([]models.MetroLine, error) {
	ql := fmt.Sprintf(`[out:json][timeout:25];
relation[type=route][route=subway](%s);
out body;`, shirazBBox)

	resp, err := s.query(ql)
	if err != nil {
		return nil, err
	}

	var lines []models.MetroLine
	for _, el := range resp.Elements {
		if el.Type != "relation" {
			continue
		}

		var stopIDs []int64
		for _, m := range el.Members {
			if m.Type == "node" && (m.Role == "stop" || m.Role == "stop_exit_only" || m.Role == "") {
				stopIDs = append(stopIDs, m.Ref)
			}
		}

		lines = append(lines, models.MetroLine{
			OsmID:    el.ID,
			Name:     el.Tags["name"],
			NameEn:   el.Tags["name:en"],
			Ref:      el.Tags["ref"],
			Colour:   el.Tags["colour"],
			From:     el.Tags["from"],
			To:       el.Tags["to"],
			Operator: el.Tags["operator"],
			Network:  el.Tags["network"],
			StopIDs:  stopIDs,
			Tags:     el.Tags,
		})
	}
	return lines, nil
}


func (s *OverpassService) FetchStationEntrances() ([]models.StationEntrance, error) {
	ql := fmt.Sprintf(`[out:json][timeout:25];
(
  node[railway=subway_entrance](%s);
  node[public_transport=stop_position][subway=yes](%s);
);
out body;`, shirazBBox, shirazBBox)

	resp, err := s.query(ql)
	if err != nil {
		return nil, err
	}

	var entrances []models.StationEntrance
	for _, el := range resp.Elements {
		if el.Type != "node" {
			continue
		}
		entrances = append(entrances, models.StationEntrance{
			OsmID:      el.ID,
			Lat:        el.Lat,
			Lon:        el.Lon,
			Name:       el.Tags["name"],
			Ref:        el.Tags["ref"],
			Wheelchair: el.Tags["wheelchair"],
			Tags:       el.Tags,
		})
	}
	return entrances, nil
}


func (s *OverpassService) FetchNearbyAmenities() ([]models.NearbyAmenity, error) {
	ql := fmt.Sprintf(`[out:json][timeout:30];
(
  node[highway=bus_stop](%s);
  node[amenity=bicycle_parking](%s);
  node[amenity=parking](%s);
  node[amenity=atm](%s);
  node[amenity=taxi](%s);
);
out body;`, shirazBBox, shirazBBox, shirazBBox, shirazBBox, shirazBBox)

	resp, err := s.query(ql)
	if err != nil {
		return nil, err
	}

	var amenities []models.NearbyAmenity
	for _, el := range resp.Elements {
		if el.Type != "node" {
			continue
		}

		kind := el.Tags["amenity"]
		if kind == "" {
			kind = el.Tags["highway"] // bus_stop
		}

		amenities = append(amenities, models.NearbyAmenity{
			OsmID: el.ID,
			Lat:   el.Lat,
			Lon:   el.Lon,
			Name:  el.Tags["name"],
			Kind:  kind,
			Tags:  el.Tags,
		})
	}
	return amenities, nil
}