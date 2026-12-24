package cityabbrev

import "testing"

func TestMatch(t *testing.T) {
	names := []string{"NORTH BAY", "NORTH HAMPTON", "LAKE HEIGHTS", "NEW YORK", "NEWARK", "GLENDALE", "GLEN ELLYN", "BROOKLYN", "SPRINGFIELD", "SPRING", "LOS ANGELES"}
	for _, tc := range []struct {
		abbr, want string
		rule       Rule
	}{
		{"NY", "NEW YORK", Initialism},
		{"LA", "LOS ANGELES", Initialism},
		{"GLNDL", "GLENDALE", Subsequence},
		{"BRKLYN", "BROOKLYN", Subsequence},
		{"SPRINGF", "SPRINGFIELD", Subsequence},
		{"GLENDAL", "GLENDALE", Subsequence},
		{"GLNEDALE", "GLENDALE", Fuzzy},
		{"N HAMPTON", "NORTH HAMPTON", Words},
		{"LAKE HTS", "LAKE HEIGHTS", Words},
		{"BK", "BROOKLYN", Subsequence},
		{"BKYN", "BROOKLYN", Subsequence},
	} {
		got := Match(tc.abbr, nil, names, nil, nil)
		if len(got) == 0 || got[0].City != tc.want || got[0].Rule != tc.rule {
			t.Errorf("Match(%q) = %+v, want first %s via %s", tc.abbr, got, tc.want, tc.rule)
		}
	}
}

// With no rule reaching a name beyond the subsequence, the name seen for the
// most ZIP Codes is the likelier reading.
func TestMatchRanksByZips(t *testing.T) {
	zips := map[string]int{"BROOKLYN": 40, "BUCKLEY": 2, "BECKLEY": 5}
	names := []string{"BUCKLEY", "BROOKLYN", "BECKLEY"}
	got := Match("BK", nil, names, func(n string) int { return zips[n] }, nil)
	if len(got) != 3 || got[0].City != "BROOKLYN" || got[1].City != "BECKLEY" || got[2].City != "BUCKLEY" {
		t.Errorf("Match(BK) = %+v, want BROOKLYN, BECKLEY, BUCKLEY by ZIP count", got)
	}
}

// A subsequence with a wide gap is not an abbreviation: NY is NEW YORK's
// initialism, and NORTH BAY (N..Y, 6 letters skipped) is not offered at all.
func TestMatchSubsequenceGap(t *testing.T) {
	for _, c := range Match("NY", nil, []string{"NORTH BAY", "NEW YORK"}, nil, nil) {
		if c.City == "NORTH BAY" {
			t.Errorf("NY reached NORTH BAY via %v", c.Rule)
		}
	}
}

// A multi-word name needs each word's initial in the abbreviation: NB reaches
// NORTH BAY, but NRTHY (gaps of 4 or less) does not, having no B.
func TestMatchInitials(t *testing.T) {
	names := []string{"NORTH BAY"}
	if got := Match("NRTHY", nil, names, nil, nil); len(got) != 0 && got[0].Rule != Fuzzy {
		t.Errorf("NRTHY reached NORTH BAY via %v", got[0].Rule)
	}
	if got := Match("NRTHBY", nil, names, nil, nil); len(got) == 0 || got[0].Rule != Subsequence {
		t.Errorf("NRTHBY = %+v, want NORTH BAY via subsequence", got)
	}
}

func TestMatchKnownRanksFirst(t *testing.T) {
	names := []string{"SAN FERNANDO", "SAN FRANCISCO", "SHAFTER"}
	got := Match("SF", []string{"SAN FRANCISCO"}, names, nil, nil)
	if len(got) != 3 || got[0].City != "SAN FRANCISCO" || got[0].Rule != Known || got[1].Rule != Initialism {
		t.Errorf("Match(SF) = %+v, want SAN FRANCISCO via known, then the initialism", got)
	}
	// A known city zipcity has not seen in the state is not offered.
	if got := Match("SF", []string{"SAN FRANCISCO"}, []string{"SHAFTER"}, nil, nil); len(got) != 1 || got[0].Rule != Subsequence {
		t.Errorf("Match(SF) without SAN FRANCISCO = %+v", got)
	}
}

func TestKnownCities(t *testing.T) {
	for _, tc := range []struct{ state, abbr, want string }{
		{"NY", "NYC", "NEW YORK"},
		{"NY", "BK", "BROOKLYN"},
		{"PA", "PHILA", "PHILADELPHIA"},
		{"NY", "BKLYN", "BROOKLYN"}, // curated, see build/generate.go
		{"NY", "BX", "BRONX"},
		{"PA", "PHILLY", "PHILADELPHIA"},
		{"NJ", "BK", ""}, // scoped to the state
		{"NY", "NY", ""}, // GeoNames has it; dropped as a state code
		{"CA", "LA", ""}, // likewise
		{"DC", "DC", ""},
	} {
		got := KnownCities(tc.state, tc.abbr)
		if (tc.want == "" && len(got) != 0) || (tc.want != "" && (len(got) != 1 || got[0] != tc.want)) {
			t.Errorf("KnownCities(%s, %s) = %v, want %q", tc.state, tc.abbr, got, tc.want)
		}
	}
}
