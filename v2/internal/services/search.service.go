package services

import (
	"sort"
	"strings"

	"shirazMetro/internal/models"
	"shirazMetro/internal/store"
)

// persianFolds normalises the Arabic/Persian character variants that differ
// between keyboards and data sources, so "زنديه" and "زندیه" both match.
var persianFolds = strings.NewReplacer(
	"ي", "ی",
	"ك", "ک",
	"ۀ", "ه",
	"ة", "ه",
	"أ", "ا",
	"إ", "ا",
	"آ", "ا",
	"ؤ", "و",
	"‌", " ", // zero-width non-joiner
	"ً", "", "ٌ", "", "ٍ", "", // tanwin
	"َ", "", "ُ", "", "ِ", "", // fatha/damma/kasra
	"ّ", "", "ْ", "", // shadda/sukun
)

func fold(s string) string {
	return strings.Join(strings.Fields(persianFolds.Replace(strings.ToLower(s))), " ")
}

// searchField is one indexed text field of a station. The station corpus never
// changes between store Builds, so folded holds the normalised form computed
// once at index time; words is its whitespace split, kept to avoid re-splitting
// on every word-prefix test.
type searchField struct {
	kind   string
	value  string
	folded string
	words  []string
}

// indexedStation is a station plus its pre-folded searchable fields.
type indexedStation struct {
	station models.RichStation
	fields  []searchField
}

// searchIndex is the folded corpus. Folding is the expensive part of a query —
// a Replacer pass, a ToLower, a Fields and a Join per field — and it used to run
// over every field of every station on every request, which dominated the cost
// of a search by an order of magnitude. The input is immutable, so it is done
// once per store generation instead.
var searchIndex memo[[]indexedStation]

func buildSearchIndex() []indexedStation {
	all := store.AllStations()
	out := make([]indexedStation, 0, len(all))
	for _, s := range all {
		out = append(out, indexedStation{station: s, fields: fieldsOf(s)})
	}
	return out
}

func indexedField(kind, value string) searchField {
	folded := fold(value)
	return searchField{kind: kind, value: value, folded: folded, words: strings.Fields(folded)}
}

func fieldsOf(s models.RichStation) []searchField {
	// One allocation sized for every field the station actually has.
	n := 3 + len(s.Landmarks) + len(s.Neighborhoods) + len(s.StreetAccess)
	fields := make([]searchField, 0, n)
	fields = append(fields,
		indexedField("id", s.ID),
		indexedField("name", s.Name),
		indexedField("name_en", s.NameEn),
	)
	for _, l := range s.Landmarks {
		fields = append(fields, indexedField("landmark", l))
	}
	for _, n := range s.Neighborhoods {
		fields = append(fields, indexedField("neighborhood", n))
	}
	for _, a := range s.StreetAccess {
		fields = append(fields, indexedField("street_access", a))
	}
	return fields
}

// SearchStations ranks stations against a free-text query in Persian or
// English, matching station names as well as landmarks, neighbourhoods and
// street access points.
func SearchStations(query, lineFilter string, limit int) models.SearchResponse {
	q := fold(query)
	resp := models.SearchResponse{Query: query, Results: []models.SearchHit{}}
	if q == "" {
		return resp
	}
	if limit <= 0 || limit > 100 {
		limit = 10
	}

	for _, idx := range searchIndex.get(buildSearchIndex) {
		if lineFilter != "" && idx.station.LineID != lineFilter {
			continue
		}

		best := models.SearchHit{}
		for _, f := range idx.fields {
			score := scoreField(q, f)
			if score > best.Score {
				best = models.SearchHit{
					Station:   idx.station,
					Score:     score,
					MatchedOn: f.kind,
					Matched:   f.value,
				}
			}
		}
		if best.Score > 0 {
			resp.Results = append(resp.Results, best)
		}
	}

	sort.SliceStable(resp.Results, func(i, j int) bool {
		if resp.Results[i].Score != resp.Results[j].Score {
			return resp.Results[i].Score > resp.Results[j].Score
		}
		return resp.Results[i].Station.ID < resp.Results[j].Station.ID
	})

	if len(resp.Results) > limit {
		resp.Results = resp.Results[:limit]
	}
	resp.Count = len(resp.Results)
	return resp
}

// scoreField grades one field match: exact beats prefix beats word-prefix beats
// substring, and a name match always outranks a landmark match.
func scoreField(q string, f searchField) int {
	value := f.folded
	if value == "" {
		return 0
	}

	base := 0
	switch {
	case value == q:
		base = 100
	case strings.HasPrefix(value, q):
		base = 80
	case hasWordPrefix(f.words, q):
		base = 60
	case strings.Contains(value, q):
		base = 40
	default:
		return 0
	}

	switch f.kind {
	case "id":
		return base + 10
	case "name", "name_en":
		return base + 5
	case "landmark":
		return base - 5
	case "neighborhood":
		return base - 8
	default:
		return base - 12
	}
}

func hasWordPrefix(words []string, q string) bool {
	for _, w := range words {
		if strings.HasPrefix(w, q) {
			return true
		}
	}
	return false
}
