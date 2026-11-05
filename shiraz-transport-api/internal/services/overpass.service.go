package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"shiraztransport/internal/configs"
	"shiraztransport/internal/models"
)

// userAgent identifies this software to the public OSM services, which require it.
const userAgent = "CityTransportAPI/2.1 (https://github.com/ParsaBordbar/shirazMetroBackend)"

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

const (
	overpassTotalBudget  = 25 * time.Second
	overpassMirrorBudget = 12 * time.Second
)

type OverpassService struct {
	client *http.Client
}

func NewOverpassService() *OverpassService {
	return &OverpassService{client: &http.Client{Timeout: overpassTotalBudget}}
}

func (s *OverpassService) query(ql string) (*overpassResponse, error) {
	body := "data=" + url.QueryEscape(ql)
	deadline := time.Now().Add(overpassTotalBudget)
	var lastErr error

	for _, endpoint := range overpassEndpoints {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			if lastErr == nil {
				lastErr = context.DeadlineExceeded
			}
			break
		}
		result, err := s.postOne(endpoint, body, min(remaining, overpassMirrorBudget))
		if err != nil {
			lastErr = err
			continue
		}
		return result, nil
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("no endpoints configured")
	}
	return nil, fmt.Errorf("all overpass mirrors failed: %w", lastErr)
}

// postOne is a separate function so the response body is closed as soon as this
// mirror is done with — deferring inside the retry loop would hold every failed
// mirror's connection open until query returned.
func (s *OverpassService) postOne(endpoint, body string, timeout time.Duration) (*overpassResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgent)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("overpass %s returned %d", endpoint, resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxOverpassBody))
	if err != nil {
		return nil, err
	}

	var result overpassResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *OverpassService) FetchMetroStations() ([]models.OverpassStation, error) {
	ql := fmt.Sprintf(`[out:json][timeout:25];
(
  node[railway=station][subway=yes](%[1]s);
  node[public_transport=station][station=subway](%[1]s);
  node[railway=station][station=subway](%[1]s);
);
out body;`, configs.City.OverpassBBox())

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
out body;`, configs.City.OverpassBBox())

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
  node[railway=subway_entrance](%[1]s);
  node[public_transport=stop_position][subway=yes](%[1]s);
);
out body;`, configs.City.OverpassBBox())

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
  node[highway=bus_stop](%[1]s);
  node[amenity=bicycle_parking](%[1]s);
  node[amenity=parking](%[1]s);
  node[amenity=atm](%[1]s);
  node[amenity=taxi](%[1]s);
);
out body;`, configs.City.OverpassBBox())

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
