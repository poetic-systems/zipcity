package zipcity

import (
	"fmt"
	"iter"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/bits-and-blooms/bloom/v3"
	"github.com/poetic-systems/addresstables/directionals"
	"github.com/poetic-systems/zipcity/generated/compiled_filter"
	"github.com/poetic-systems/zipcity/internal/bloomdata"
	"github.com/poetic-systems/zipcity/internal/bloomkeys"
	"github.com/poetic-systems/zipcity/internal/cityabbrev"
	"github.com/poetic-systems/zipcity/internal/conflictedabrev"
	"github.com/poetic-systems/zipcity/internal/matchcache"
	"github.com/poetic-systems/zipcity/internal/zipcities"
	"github.com/poetic-systems/zipcity/pkg/filterfs"
	"github.com/poetic-systems/zipcity/pkg/filterfs/embedded"
)

// DefaultMatchCacheSize is how many distinct Match results New's ZipCity
// keeps per cache when New is not given WithMatchCacheSize. go-projectusat
// generates several candidate readings per address and often asks the same
// (zip, street) or (city, state, street) pair more than once while doing
// so (poetic-systems/zipcity#75) — 4096 is an assumed starting point sized
// to cover a request's worth of candidates many times over, not a measured
// one.
const DefaultMatchCacheSize = 4096

type zipStreetKey struct {
	zip, street string
}

type cityStateStreetKey struct {
	city, state, street string
}

type ZipCity struct {
	fs                   filterfs.Init
	filters              *bloomdata.BloomData
	zipsByStateCity      func() map[string][]string
	citiesByState        func() map[string][]string
	matchCacheSize       int
	noKnownAbbreviations bool
	zipStreetCache       *matchcache.Cache[zipStreetKey, Match]
	cityStateStreetCache *matchcache.Cache[cityStateStreetKey, Match]
}

type Option func(*ZipCity)

func WithFilterFS(ffs filterfs.InitFunc) Option {
	return func(zc *ZipCity) {
		zc.fs = ffs
	}
}

// WithMatchCacheSize bounds how many distinct MatchZipAndStreet results and
// how many distinct MatchCityStateAndStreet results New's ZipCity each keep
// before evicting the least-recently-used one. A negative n disables both
// caches; MatchZipAndStreet and MatchCityStateAndStreet still work, just
// without memoization. n == 0 is "not set" and selects DefaultMatchCacheSize.
func WithMatchCacheSize(n int) Option {
	return func(zc *ZipCity) {
		zc.matchCacheSize = n
	}
}

// WithoutKnownAbbreviations leaves the Known rule out of CitiesMatching and
// CitiesMatchingStreet, so an abbreviation is read only by the rules that
// test it against the city names. The Known table is a small best-effort
// seed for low-quality input (see internal/cityabbrev/known.go); a caller
// that would rather not consult it turns it off here. A caller that keeps it
// can also tell its candidates apart: their Rule prints as "known".
func WithoutKnownAbbreviations() Option {
	return func(zc *ZipCity) {
		zc.noKnownAbbreviations = true
	}
}

func New(opts ...Option) (*ZipCity, error) {
	zc := &ZipCity{}
	for _, opt := range opts {
		opt(zc)
	}

	if zc.fs == nil {
		WithFilterFS(embedded.PrepareFS)(zc)
	}
	if zc.matchCacheSize == 0 {
		WithMatchCacheSize(DefaultMatchCacheSize)(zc)
	}

	files, err := zc.fs.PrepareFS()
	if err != nil {
		return nil, err
	}
	b, err := bloomdata.New(files)
	if err != nil {
		return nil, err
	}

	zc.filters = b
	zc.zipStreetCache = matchcache.New[zipStreetKey, Match](zc.matchCacheSize)
	zc.cityStateStreetCache = matchcache.New[cityStateStreetKey, Match](zc.matchCacheSize)

	// zipsByStateCity inverts compiled_filter.ZipCityNames() — ZIP Code to state
	// to city names — into state and city to the ZIP Codes seen there, keyed
	// the way CheckZipAndCity keys a city (bloomkeys.Normalize the state,
	// bloomkeys.City the name) so a caller's spelling and case do not matter.
	// Built once on first use and sorted then, rather than on every call, since
	// the table it inverts is itself fixed for the life of the process.
	zc.zipsByStateCity = sync.OnceValue(func() map[string][]string {
		inverted := map[string][]string{}
		for zip, states := range zc.filters.ZipCityNames() {
			for state, names := range states {
				for _, name := range names {
					key := state + ":" + name.City
					inverted[key] = append(inverted[key], zip)
				}
			}
		}
		// A name both sources offered lands here once per source, so the codes are
		// compacted as well as sorted: which sources named a code is not a fact
		// about the list of codes.
		for key := range inverted {
			slices.Sort(inverted[key])
			inverted[key] = slices.Compact(inverted[key])
		}
		return inverted
	})

	// citiesByState is the city names seen in each state, sorted, for
	// CitiesMatching to scan. Derived from zipsByStateCity's keys.
	zc.citiesByState = sync.OnceValue(func() map[string][]string {
		out := map[string][]string{}
		for key := range zc.zipsByStateCity() {
			state, city, _ := strings.Cut(key, ":")
			out[state] = append(out[state], city)
		}
		for _, cities := range out {
			slices.Sort(cities)
		}
		return out
	})

	return zc, nil
}

var zip5pattern = regexp.MustCompile(`^\d{5}$`)

// ZipStreetFalsePositiveRate and CityStreetFalsePositiveRate are the false
// positive rates the zip-street and city-street compiled filters were each
// built with. Each key a filter is asked is independently wrong at its own
// filter's rate; Asked is how many keys a Match asked, for weighing the
// chance that any of them was. They are separate constants, rather than one
// shared rate, so that one filter type's rate can change without changing
// the other's API.
const (
	ZipStreetFalsePositiveRate  = compiled_filter.ZipStreetFalsePositiveRate
	CityStreetFalsePositiveRate = compiled_filter.CityStreetFalsePositiveRate
)

// Match is how a street was found: the street itself is in the filter, or
// it is not but directional variants of it are (W FOX PARK DR for FOX PARK
// DR). Every key a filter says yes to is wrong independently at the rate
// its filter was built with — ZipStreetFalsePositiveRate for
// MatchZipAndStreet, CityStreetFalsePositiveRate for
// MatchCityStateAndStreet — no matter how many keys were asked to get
// there. But Asked, how many were asked (1 for an exact hit; 1 plus the
// number of variants tried otherwise), bounds the chance that *any*
// reported variant is spurious: 1-(1-rate)^Asked. A caller who does not
// know whether the input's directional was wrong or missing needs that
// bound, not just the variants themselves.
type Match struct {
	Exact    bool
	Variants []string
	Asked    int
}

// Found is true for an exact match or any variant.
func (m Match) Found() bool {
	return m.Exact || len(m.Variants) > 0
}

// The keys hold the Pub 28 abbreviations, so those are the variants tried.
// Puerto Rico's Spanish set is not: TIGER records almost no directionals
// there (see featnames).
var pub28Directionals = slices.Collect(func(yield func(string) bool) {
	for d := range directionals.English() {
		if !yield(d.Short) {
			return
		}
	}
})

// directionalVariants adds each directional the street does not already
// carry, in front and behind: 9200 S tries W 9200 S but not 9200 S N.
func directionalVariants(street string) []string {
	parts := strings.Fields(strings.ToUpper(street))
	if len(parts) == 0 {
		return nil
	}
	variants := []string{}
	if !slices.Contains(pub28Directionals, parts[0]) {
		for _, d := range pub28Directionals {
			variants = append(variants, d+" "+strings.Join(parts, " "))
		}
	}
	if !slices.Contains(pub28Directionals, parts[len(parts)-1]) {
		for _, d := range pub28Directionals {
			variants = append(variants, strings.Join(parts, " ")+" "+d)
		}
	}
	return variants
}

// match tests the street's own key, and the keys of its directional
// variants only when that misses.
func match(f *bloom.BloomFilter, key func(street string) string, street string) Match {
	if f.TestString(key(street)) {
		return Match{Exact: true, Asked: 1}
	}
	variants := directionalVariants(street)
	m := Match{Asked: 1 + len(variants)}
	for _, v := range variants {
		if f.TestString(key(v)) {
			m.Variants = append(m.Variants, v)
		}
	}
	return m
}

func (zc *ZipCity) zipStreetFilter(zip, street string) (*bloom.BloomFilter, error) {
	if !zip5pattern.MatchString(zip) {
		return nil, fmt.Errorf("5-digit zip code required")
	}

	if len(street) < 1 {
		return nil, fmt.Errorf("street required")
	}

	filterId, err := compiled_filter.ZipStreetFilterForZip(zip)
	if err != nil {
		return nil, fmt.Errorf("Unable to identify bloom filter for zip: %w", err)
	}

	f, err := zc.filters.LoadFilter(filterId)
	if err != nil {
		return nil, fmt.Errorf("Unable to load bloom filter: %w", err)
	}
	return f, nil
}

func (zc *ZipCity) cityStreetFilter(city, state, street string) (*bloom.BloomFilter, error) {
	if len(city) < 1 {
		return nil, fmt.Errorf("city required")
	}

	if len(state) != 2 {
		return nil, fmt.Errorf("2-letter state abbreviation required")
	}

	if len(street) < 1 {
		return nil, fmt.Errorf("street required")
	}

	filterId, err := compiled_filter.CityStreetFilterForState(state)
	if err != nil {
		return nil, fmt.Errorf("Unable to identify bloom filter for state: %w", err)
	}

	f, err := zc.filters.LoadFilter(filterId)
	if err != nil {
		return nil, fmt.Errorf("Unable to load bloom filter: %w", err)
	}
	return f, nil
}

// CheckZipAndCity reports whether a city name has been seen for a ZIP Code,
// state-blind, the way the zip-city filter's key used to be. It is now an
// exact answer, with no false positive rate to weigh, read straight from
// compiled_filter.ZipCityNames() — the same table CitiesKnownFor reads. See
// poetic-systems/zipcity#55.
func (zc *ZipCity) CheckZipAndCity(zip, city string) (bool, error) {
	if !zip5pattern.MatchString(zip) {
		return false, fmt.Errorf("5-digit zip code required")
	}

	if len(city) < 1 {
		return false, fmt.Errorf("city required")
	}

	name := bloomkeys.City(city)
	for _, names := range zc.filters.ZipCityNames()[bloomkeys.Normalize(zip)] {
		if slices.ContainsFunc(names, func(n zipcities.Name) bool { return n.City == name }) {
			return true, nil
		}
	}
	return false, nil
}

// ConflictedAbbreviationFalsePositiveRate is the false positive rate the
// conflicted-abbreviation filter was built with: the generator builds it at
// CityStreetFalsePositiveRate.
const ConflictedAbbreviationFalsePositiveRate = compiled_filter.CityStreetFalsePositiveRate

// ConflictedAbbreviationReadings says which readings of a conflicted word
// (CT: COURT or CONNECTICUT; MT: MOUNT or MONTANA; NE; ST; DR) the street and
// city names in the data support beside the words around it. prev and next
// are the words before and after it in the name, either empty when the word
// is first or last. MT beside ZION supports MOUNT, since MOUNT ZION is a
// name and MONTANA ZION is not.
//
// Readings come back abbreviation first, then in the order the spellings
// are listed for it. None means the data has never seen the word beside
// those neighbors; more than one means more than one reading fits, or a
// false positive, which the filter cannot tell apart. Each reading is wrong
// at ConflictedAbbreviationFalsePositiveRate. A word that is not conflicted
// has no readings.
//
// It is an error to ask of data generated before the filter existed. See
// poetic-systems/zipcity#79.
func (zc *ZipCity) ConflictedAbbreviationReadings(word, prev, next string) ([]string, error) {
	f := zc.filters.ConflictedAbbreviation()
	if f == nil {
		return nil, fmt.Errorf("conflicted abbreviation filter not in this data")
	}
	return conflictedabrev.Readings(f, word, prev, next), nil
}

func (zc *ZipCity) CheckZipAndStreet(zip, street string) (bool, error) {
	f, err := zc.zipStreetFilter(zip, street)
	if err != nil {
		return false, err
	}

	return f.TestString(bloomkeys.KeyZipStreet(zip, street)), nil
}

// MatchZipAndStreet is CheckZipAndStreet that also looks for the street's
// directional variants when the street itself is not found. go-projectusat
// generates several candidate readings per address, and more than one of
// them often asks this exact (zip, street) pair — so the result is
// memoized: the filter data underneath it cannot change within a process,
// making this a pure CPU optimization at the cost of some memory. See
// poetic-systems/zipcity#75.
func (zc *ZipCity) MatchZipAndStreet(zip, street string) (Match, error) {
	key := zipStreetKey{zip: zip, street: street}
	if m, ok := zc.zipStreetCache.Get(key); ok {
		return m, nil
	}

	f, err := zc.zipStreetFilter(zip, street)
	if err != nil {
		return Match{}, err
	}

	m := match(f, func(s string) string { return bloomkeys.KeyZipStreet(zip, s) }, street)
	zc.zipStreetCache.Add(key, m)
	return m, nil
}

func (zc *ZipCity) CheckCityStateAndStreet(city, state, street string) (bool, error) {
	f, err := zc.cityStreetFilter(city, state, street)
	if err != nil {
		return false, err
	}

	return f.TestString(bloomkeys.KeyCityStateStreet(city, state, street)), nil
}

// MatchCityStateAndStreet is CheckCityStateAndStreet that also looks for the
// street's directional variants when the street itself is not found.
// Memoized for the same reason as MatchZipAndStreet — see its comment and
// poetic-systems/zipcity#75.
func (zc *ZipCity) MatchCityStateAndStreet(city, state, street string) (Match, error) {
	key := cityStateStreetKey{city: city, state: state, street: street}
	if m, ok := zc.cityStateStreetCache.Get(key); ok {
		return m, nil
	}

	f, err := zc.cityStreetFilter(city, state, street)
	if err != nil {
		return Match{}, err
	}

	m := match(f, func(s string) string { return bloomkeys.KeyCityStateStreet(city, state, s) }, street)
	zc.cityStateStreetCache.Add(key, m)
	return m, nil
}

// CitiesKnownFor yields the state and city names known for a ZIP Code —
// GeoNames postal cities, the TIGER place names beside its streets, and the
// Postal Service's own delivery unit for the code — each under the state its
// source placed it in, states ascending and names ascending within a state. A
// name more than one source offered is yielded once. It is the relation
// CheckZipAndCity is built from, read out for a caller holding a ZIP Code and
// no city to ask about.
//
// It is a starting point, not an answer: the list is neither complete nor
// preferred-first, and a name's absence from it is not evidence against that
// name. A code nothing was seen for yields nothing. A caller who needs to
// weigh the names rather than just enumerate them wants
// CitiesRecommendedFor. See poetic-systems/zipcity#17.
func (zc *ZipCity) CitiesKnownFor(zip string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		zip = bloomkeys.Normalize(zip)
		table := zc.filters.ZipCityNames()
		for _, state := range slices.Sorted(maps.Keys(table[zip])) {
			for _, city := range table.Names(zip, state) {
				if !yield(state, city) {
					return
				}
			}
		}
	}
}

// CitiesRecommendedFor yields the state and city names to write on a last
// line for a ZIP Code — the preferred city, states ascending and names
// ascending within a state.
//
// It is a subset of what CitiesKnownFor yields, marked out because it is a
// different kind of claim from "a source associated this name with the
// code": it picks one. Precedence is the GeoNames city, else the Postal
// Service's delivery unit, else the one TIGER place the code has. GeoNames
// leads because it names nearly every ZIP Code and tracks the Postal
// Service's preferred city; a post office row's LOCALE NAME is the office's
// town, which is often the next town over. A code with several TIGER places
// and no GeoNames or USPS name yields none, rather than a guess among
// places. The preferred name is still not a guarantee — a code is often
// delivered from an office in the next town, so it is not always the name
// the addressee writes — but a caller choosing between several names
// should know which one is preferred. Most codes yield one name, a few
// yield several where more than one office delivers into them. See
// poetic-systems/zipcity#48.
func (zc *ZipCity) CitiesRecommendedFor(zip string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		zip = bloomkeys.Normalize(zip)
		table := zc.filters.ZipCityNames()
		// One pass over the states this ZIP Code reaches, collecting
		// each source's names in state-then-city order. The table is
		// decoded once for the life of the ZipCity, and one ZIP Code
		// reaches few states and names, so there is nothing here worth
		// memoizing.
		bySource := map[zipcities.Source][][2]string{}
		for _, state := range slices.Sorted(maps.Keys(table[zip])) {
			for _, source := range []zipcities.Source{zipcities.Geonames, zipcities.USPS, zipcities.Tiger} {
				for _, city := range table.NamesFrom(zip, state, source) {
					bySource[source] = append(bySource[source], [2]string{state, city})
				}
			}
		}
		for _, source := range []zipcities.Source{zipcities.Geonames, zipcities.USPS} {
			for _, stateCity := range bySource[source] {
				if !yield(stateCity[0], stateCity[1]) {
					return
				}
			}
			if len(bySource[source]) > 0 {
				return
			}
		}
		// Only a sole TIGER place is a recommendation; several distinct
		// places means the code straddles them, and either could be the
		// one the addressee writes. The same city under two states is
		// one place, and both states are kept.
		cities := map[string]bool{}
		for _, stateCity := range bySource[zipcities.Tiger] {
			cities[stateCity[1]] = true
		}
		if len(cities) != 1 {
			return
		}
		for _, stateCity := range bySource[zipcities.Tiger] {
			if !yield(stateCity[0], stateCity[1]) {
				return
			}
		}
	}
}

// ZipsKnownFor yields the ZIP Codes a city name has been seen for in a
// state, ascending. It is CitiesKnownFor read the other way, for a caller
// holding a city and state and no ZIP Code to ask about.
//
// It is a starting point, not an answer: the list is neither complete nor
// preferred-first, and a code's absence from it is not evidence against
// that code. A city nothing was seen for yields nothing. See
// poetic-systems/addressparsers#17.
func (zc *ZipCity) ZipsKnownFor(state, city string) iter.Seq[string] {
	return func(yield func(string) bool) {
		key := bloomkeys.Normalize(state) + ":" + bloomkeys.City(city)
		for _, zip := range zc.zipsByStateCity()[key] {
			if !yield(zip) {
				return
			}
		}
	}
}

// CityCandidate is a city name offered as a reading of an abbreviation, and
// how it was reached. See CitiesMatching.
type CityCandidate = cityabbrev.Candidate

// CitiesMatching ranks the cities seen in a state as readings of an
// abbreviated city name, for a caller with no ZIP Code to look the city up
// by: a known abbreviation (NYC for NEW YORK, from a small GeoNames-seeded
// table scoped to the state; see WithoutKnownAbbreviations), initialism (NY
// for NEW YORK), subsequence (GLNDL for GLENDALE: the
// first letter, then the rest in order), then a fuzzy match. Strongest rule
// first. Like ZipsKnownFor it is a starting
// point, not an answer: an empty result is not evidence against the
// abbreviation. See poetic-systems/zipcity#83.
func (zc *ZipCity) CitiesMatching(state, abbr string) []CityCandidate {
	return zc.citiesMatching(state, abbr, nil)
}

func (zc *ZipCity) citiesMatching(state, abbr string, fuzzyOK func(city string) bool) []CityCandidate {
	state, abbr = bloomkeys.Normalize(state), bloomkeys.City(abbr)
	var known []string
	if !zc.noKnownAbbreviations {
		known = cityabbrev.KnownCities(state, abbr)
	}
	zips := zc.zipsByStateCity()
	return cityabbrev.Match(abbr, known, zc.citiesByState()[state],
		func(city string) int { return len(zips[state+":"+city]) }, fuzzyOK)
}

// CitiesMatchingStreet is CitiesMatching for a caller who also has the street
// line. A candidate city the street has been seen in (as written, or by one
// of its directional variants, as MatchCityStateAndStreet does) is marked
// StreetFound. The street never outranks a rule: candidates keep
// CitiesMatching's rule order, and within one rule the StreetFound ones come
// first. The expensive fuzzy rule only
// runs on cities the street was found in first; only when that, and the
// initialism and subsequence rules, reach nothing does it run on every city.
// An empty street is
// CitiesMatching.
//
// The street check is a bloom filter, so a hit can be a false positive, and a
// miss is not evidence against a city: the street may simply not be in the
// data. See poetic-systems/zipcity#83.
func (zc *ZipCity) CitiesMatchingStreet(state, abbr, street string) []CityCandidate {
	if strings.TrimSpace(street) == "" {
		return zc.CitiesMatching(state, abbr)
	}
	// The street check (a bloom lookup) is far cheaper than the fuzzy edit
	// distance, so fuzzy only considers cities the street was found in.
	seen := map[string]bool{}
	found := func(city string) bool {
		f, ok := seen[city]
		if !ok {
			m, err := zc.MatchCityStateAndStreet(city, state, street)
			f = err == nil && (m.Exact || len(m.Variants) > 0)
			seen[city] = f
		}
		return f
	}
	out := zc.citiesMatching(state, abbr, found)
	for i := range out {
		out[i].StreetFound = found(out[i].City)
	}
	slices.SortStableFunc(out, func(a, b CityCandidate) int {
		switch {
		case a.Rule != b.Rule || a.StreetFound == b.StreetFound:
			return 0 // the street breaks ties within a rule; it never reorders rules
		case a.StreetFound:
			return -1
		}
		return 1
	})
	return out
}
