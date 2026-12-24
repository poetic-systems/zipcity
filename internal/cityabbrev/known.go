package cityabbrev

import (
	_ "embed"
	"strings"
)

// known.tsv is the table behind the Known rule: one line per state,
// abbreviation and city, written by build/generate.go.
//
// Where it comes from: the GeoNames gazetteer export
// (https://download.geonames.org/export/dump/), licensed CC BY 4.0, which
// requires attribution. GeoNames tags some alternate names of a place with the
// pseudo-language "abbr" (NYC, BK, PHILA) and flags others as both short and
// colloquial (KCMO, SALT LAKE). Those rows, for populated places in the United
// States, are the seed. The file header carries the date it was fetched.
//
// What it does: an abbreviation the table names for a city in the caller's
// state reaches that city by Known, ranked ahead of every other rule. The
// table is keyed by state, so BK reaches BROOKLYN only in NY. Rows whose
// abbreviation equals a state code are dropped when the table is generated:
// GeoNames gives NY for New York City and LA for Los Angeles, and in an
// address those are the state.
//
// Limitations: it is a seed of about twenty rows, not an authoritative list,
// and there is none to be had (the USPS City State Product is not usable).
// Colloquial coverage is thin: SI is not in it (BKLYN, BX and PHILLY are curated by hand in build/generate.go), and LA
// is dropped as a state code; the other rules still reach some of these. A
// row is only as good as the volunteer edit behind it. An abbreviation can
// mean different cities in different states (KCK in KS, KCMO in MO), which
// state scoping handles, but within a state the table holds whatever GeoNames
// says.
//
//go:embed known.tsv
var knownTSV string

// knownCities maps "STATE:ABBR" to the cities the table names for it.
var knownCities = func() map[string][]string {
	m := map[string][]string{}
	for line := range strings.Lines(knownTSV) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) != 3 || strings.HasPrefix(f[0], "#") {
			continue
		}
		m[f[0]+":"+f[1]] = append(m[f[0]+":"+f[1]], f[2])
	}
	return m
}()

// KnownCities is the cities the Known table names for abbr in state. Both
// are expected normalized (bloomkeys.Normalize the state, bloomkeys.City the
// abbreviation).
func KnownCities(state, abbr string) []string {
	return knownCities[state+":"+abbr]
}
