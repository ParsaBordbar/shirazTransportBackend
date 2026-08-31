package store

import (
	"testing"

	"shirazMetro/internal/configs"
)

func TestMain(m *testing.M) {
	if err := configs.LoadAll(); err != nil {
		panic("configs.LoadAll: " + err.Error())
	}
	if err := Build(); err != nil {
		panic("store.Build: " + err.Error())
	}
	m.Run()
}

func TestBuildAcceptsShippedDatasets(t *testing.T) {
	if len(AllStations()) == 0 {
		t.Fatal("no stations were indexed")
	}
	for _, line := range LineIDs() {
		if len(StationsOnLine(line)) == 0 {
			t.Errorf("line %q has no stations", line)
		}
	}
}

func TestStationIndexesAgree(t *testing.T) {
	for _, s := range AllStations() {
		got, ok := StationByID(s.ID)
		if !ok {
			t.Errorf("StationByID(%q) missing", s.ID)
			continue
		}
		if got.Name != s.Name {
			t.Errorf("StationByID(%q).Name = %q, want %q", s.ID, got.Name, s.Name)
		}
		if _, ok := IndexOnLine(s.ID); !ok {
			t.Errorf("IndexOnLine(%q) missing", s.ID)
		}
	}
}

func TestStationsOnLineAreContiguouslyOrdered(t *testing.T) {
	for _, line := range LineIDs() {
		for i, s := range StationsOnLine(line) {
			idx, ok := IndexOnLine(s.ID)
			if !ok {
				t.Errorf("%s: IndexOnLine(%q) missing", line, s.ID)
				continue
			}
			if idx != i {
				t.Errorf("%s: IndexOnLine(%q) = %d, want %d", line, s.ID, idx, i)
			}
			if s.LineID != line {
				t.Errorf("%s: station %q claims line_id %q", line, s.ID, s.LineID)
			}
		}
	}
}

func TestTransferEdgesAreBidirectional(t *testing.T) {
	for _, s := range AllStations() {
		for _, e := range Neighbors(s.ID) {
			if e.Kind != EdgeTransfer {
				continue
			}
			found := false
			for _, back := range Neighbors(e.To) {
				if back.Kind == EdgeTransfer && back.To == s.ID {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("transfer %s -> %s has no reverse edge", s.ID, e.To)
			}
			if e.Minutes != TransferMinutes {
				t.Errorf("transfer %s -> %s costs %d minutes, want %d", s.ID, e.To, e.Minutes, TransferMinutes)
			}
		}
	}
}

func TestEveryEdgeTargetResolves(t *testing.T) {
	for _, s := range AllStations() {
		for _, e := range Neighbors(s.ID) {
			if _, ok := StationByID(e.To); !ok {
				t.Errorf("edge %s -> %s points at an unknown station", s.ID, e.To)
			}
			if e.Minutes <= 0 {
				t.Errorf("edge %s -> %s has non-positive weight %d", s.ID, e.To, e.Minutes)
			}
		}
	}
}

func TestGraphIsConnected(t *testing.T) {
	all := AllStations()
	if len(all) == 0 {
		t.Skip("no stations")
	}

	seen := map[string]bool{all[0].ID: true}
	queue := []string{all[0].ID}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, e := range Neighbors(id) {
			if !seen[e.To] {
				seen[e.To] = true
				queue = append(queue, e.To)
			}
		}
	}

	for _, s := range all {
		if !seen[s.ID] {
			t.Errorf("station %s is unreachable from %s", s.ID, all[0].ID)
		}
	}
}

func TestInterchangesHavePartners(t *testing.T) {
	for _, s := range Interchanges() {
		partners := PartnersOf(s.ID)
		if len(partners) == 0 {
			t.Errorf("interchange %s has no partner", s.ID)
			continue
		}
		for _, p := range partners {
			partner, ok := StationByID(p)
			if !ok {
				t.Errorf("interchange %s references unknown partner %s", s.ID, p)
				continue
			}
			if partner.LineID == s.LineID {
				t.Errorf("interchange %s partners with %s on the same line %q", s.ID, p, s.LineID)
			}
		}
	}
}

func TestTravelMinutesIsSymmetricAndMonotonic(t *testing.T) {
	for _, line := range LineIDs() {
		n := len(StationsOnLine(line))
		if n < 3 {
			continue
		}
		if got := TravelMinutes(line, 0, 0); got != 0 {
			t.Errorf("TravelMinutes(%s, 0, 0) = %d, want 0", line, got)
		}
		forward := TravelMinutes(line, 0, n-1)
		backward := TravelMinutes(line, n-1, 0)
		if forward != backward {
			t.Errorf("TravelMinutes(%s) = %d forward but %d backward", line, forward, backward)
		}
		if short := TravelMinutes(line, 0, 1); short >= forward {
			t.Errorf("TravelMinutes(%s, 0, 1) = %d is not shorter than the full line (%d)", line, short, forward)
		}
	}
}

func TestFareAndLineLookups(t *testing.T) {
	for _, line := range LineIDs() {
		if _, ok := LineByID(line); !ok {
			t.Errorf("LineByID(%q) missing; the line has stations but no metadata", line)
		}
	}
}
