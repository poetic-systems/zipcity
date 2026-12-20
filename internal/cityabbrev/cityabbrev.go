// Package cityabbrev ranks the city names of one state as readings of an
// abbreviation, for a caller who has an abbreviated city and no ZIP Code to
// look it up by. See poetic-systems/zipcity#83 and
// PortobelloAuth/go-projectusat#262.
//
// Each Rule is one way a person shortens a name. A candidate is the name plus
// the strongest rule that reached it, so a caller can weigh "NY is the
// initialism of NEW YORK" differently from "GLNDALE is within one edit of
// GLENDALE". This is exploration: the rules and their order are a starting
// point to argue with, not settled.
//
// The Known rule is the one rule that is a table rather than a test: a short
// list of abbreviations people actually use for a city (NYC, BK, PHILA, SLC),
// seeded from GeoNames. See known.go for where it comes from and what it does
// not cover.
package cityabbrev

import (
	"slices"
	"strings"

	"github.com/hbollon/go-edlib"
	"github.com/poetic-systems/addresstables/cityabbreviations"
	"github.com/poetic-systems/addresstables/directionals"
	"github.com/poetic-systems/addresstables/streetsuffixes"
)

// Rule is how an abbreviation reaches a name, strongest first.
type Rule int

const (
	Known       Rule = iota // NYC -> NEW YORK, BK -> BROOKLYN: the Known table names it for this state
	Initialism              // NY -> NEW YORK, LA -> LOS ANGELES
	Words                   // N HAMPTON -> NORTH HAMPTON, FALLS CH -> FALLS CHURCH: each word is the name's word or a table abbreviation of it
	Subsequence             // GLNDL -> GLENDALE, BKLYN -> BROOKLYN: first letter kept, rest in order
	Fuzzy                   // GLNDALE -> GLENDALE, within a Damerau-Levenshtein threshold
)

var ruleNames = [...]string{"known", "initialism", "words", "subsequence", "fuzzy"}

func (r Rule) String() string { return ruleNames[r] }

// Candidate is a city name and the strongest rule that reached it.
type Candidate struct {
	City  string
	Rule  Rule
	Score float32 // similarity in [0,1]; 1 for the exact rules
	Zips  int     // ZIP Codes the name has been seen for: a proxy for how likely a person means it

	// StreetFound is set by a caller that asked whether a street exists in
	// the city (see zipcity.CitiesMatchingStreet). Bloom filters can give
	// false positives, so it is a strong signal, not proof.
	StreetFound bool
}

// MinFuzzy is the similarity below which Fuzzy does not offer a name.
const MinFuzzy = 0.8

// Match ranks names as readings of abbr: by rule, then ZIP count descending
// (zips may be nil), then score descending, then name. abbr and names are
// expected normalized (bloomkeys.City). A name equal to abbr is not an
// abbreviation of itself and is skipped. A name in known (the caller's
// KnownCities, or nil to leave the Known rule out) is reached by Known. The Fuzzy rule is the expensive one
// (an edit distance per name) and the weakest, so it only runs when the
// cheaper rules reached nothing. fuzzyOK, if non-nil, is asked before each
// edit distance and a name it rejects is skipped: a caller with a cheaper
// test (a bloom filter lookup) puts it there. If the gated pass reaches
// nothing, fuzzy runs once more without the gate.
func Match(abbr string, known, names []string, zips func(name string) int, fuzzyOK func(name string) bool) []Candidate {
	abbr = strings.TrimSpace(abbr)
	if abbr == "" {
		return nil
	}
	var out []Candidate
	for _, name := range names {
		if name != abbr {
			if slices.Contains(known, name) {
				out = append(out, Candidate{City: name, Rule: Known, Score: 1})
			} else if c, ok := reach(abbr, name); ok {
				out = append(out, c)
			}
		}
	}
	// Fuzzy runs gated by fuzzyOK first; only if that reaches nothing does it
	// run ungated, so a street found nowhere still gets a fuzzy reading.
	for pass := 0; len(out) == 0 && pass < 2; pass++ {
		if pass == 1 && fuzzyOK == nil {
			break // the first pass was already ungated
		}
		for _, name := range names {
			if name == abbr || (pass == 0 && fuzzyOK != nil && !fuzzyOK(name)) {
				continue
			}
			if c, ok := fuzzy(abbr, name); ok {
				out = append(out, c)
			}
		}
	}
	if zips != nil {
		for i := range out {
			out[i].Zips = zips(out[i].City)
		}
	}
	slices.SortFunc(out, func(a, b Candidate) int {
		switch {
		case a.Rule != b.Rule:
			return int(a.Rule) - int(b.Rule)
		case a.Zips != b.Zips:
			return b.Zips - a.Zips
		case a.Score != b.Score:
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		return strings.Compare(a.City, b.City)
	})
	return out
}

func reach(abbr, name string) (Candidate, bool) {
	switch {
	case initialism(name) == abbr:
		return Candidate{City: name, Rule: Initialism, Score: 1}, true
	case words(abbr, name):
		return Candidate{City: name, Rule: Words, Score: 1}, true
	case subsequence(abbr, name):
		return Candidate{City: name, Rule: Subsequence, Score: float32(len(abbr)) / float32(len(name))}, true
	}
	return Candidate{}, false
}

// fuzzy offers name when abbr is within MinFuzzy of it. A similarity of
// MinFuzzy needs the lengths within (1-MinFuzzy) of each other, which rules
// most names out before any edit distance is computed.
func fuzzy(abbr, name string) (Candidate, bool) {
	if d := len(abbr) - len(name); float32(max(d, -d)) > (1-MinFuzzy)*float32(max(len(abbr), len(name))) {
		return Candidate{}, false
	}
	if s, err := edlib.StringsSimilarity(abbr, name, edlib.DamerauLevenshtein); err == nil && s >= MinFuzzy {
		return Candidate{City: name, Rule: Fuzzy, Score: s}, true
	}
	return Candidate{}, false
}

// expansions maps a word to the full words the addresstables abbreviation
// tables say it stands for: MT -> MOUNT, N -> NORTH, HTS -> HEIGHTS.
var expansions = func() map[string][]string {
	m := map[string][]string{}
	add := func(short, full string) {
		if short != full && !slices.Contains(m[short], full) {
			m[short] = append(m[short], full)
		}
	}
	for a := range cityabbreviations.All() {
		add(a.Short, a.Full)
	}
	for d := range directionals.English() {
		add(d.Short, d.Full)
	}
	for s := range streetsuffixes.All() {
		for _, alt := range s.Alt {
			add(alt, s.Primary)
		}
	}
	return m
}()

// words reports whether abbr and name have the same number of words (two or
// more) and each abbr word is name's word or an abbreviation the tables give
// for it, with at least one word abbreviated.
func words(abbr, name string) bool {
	a, n := strings.Fields(abbr), strings.Fields(name)
	if len(a) < 2 || len(a) != len(n) {
		return false
	}
	for i := range a {
		if a[i] != n[i] && !slices.Contains(expansions[a[i]], n[i]) {
			return false
		}
	}
	return true
}

func initialism(name string) string {
	words := strings.Fields(name)
	if len(words) < 2 {
		return ""
	}
	var b strings.Builder
	for _, w := range words {
		b.WriteByte(w[0])
	}
	return b.String()
}

// MaxGap is the most letters of name that may be skipped between two
// consecutive letters of abbr in a Subsequence reading: BK reaches BROOKLYN
// (3 skipped) but NY does not reach NORTH BAY (6 skipped). The tail after the
// last letter is not a gap, so SPRINGF still reaches SPRINGFIELD.
const MaxGap = 4

// subsequence reports whether abbr starts with name's first letter and the
// rest of abbr's letters appear in name in order, with at most MaxGap letters
// skipped between consecutive ones. Spaces in name are not letters.
//
// A multi-word name also needs the first letter of each of its words to appear
// in abbr, in order, however small the gaps: NY does not abbreviate NORTH BAY.
func subsequence(abbr, name string) bool {
	if abbr[0] != name[0] || !hasInitials(abbr, name) {
		return false
	}
	rest := strings.ReplaceAll(name[1:], " ", "")
	for i := 1; i < len(abbr); i++ {
		j := strings.IndexByte(rest, abbr[i])
		if j < 0 || j > MaxGap {
			return false
		}
		rest = rest[j+1:]
	}
	return true
}

// hasInitials reports whether the first letters of name's words appear in
// abbr in order.
func hasInitials(abbr, name string) bool {
	for _, w := range strings.Fields(name) {
		j := strings.IndexByte(abbr, w[0])
		if j < 0 {
			return false
		}
		abbr = abbr[j+1:]
	}
	return true
}
