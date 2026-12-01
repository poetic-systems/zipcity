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
		got := Match(tc.abbr, names, nil, nil)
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
	got := Match("BK", names, func(n string) int { return zips[n] }, nil)
	if len(got) != 3 || got[0].City != "BROOKLYN" || got[1].City != "BECKLEY" || got[2].City != "BUCKLEY" {
		t.Errorf("Match(BK) = %+v, want BROOKLYN, BECKLEY, BUCKLEY by ZIP count", got)
	}
}

// A subsequence with a wide gap is not an abbreviation: NY is NEW YORK's
// initialism, and NORTH BAY (N..Y, 6 letters skipped) is not offered at all.
func TestMatchSubsequenceGap(t *testing.T) {
	for _, c := range Match("NY", []string{"NORTH BAY", "NEW YORK"}, nil, nil) {
		if c.City == "NORTH BAY" {
			t.Errorf("NY reached NORTH BAY via %v", c.Rule)
		}
	}
}

// A multi-word name needs each word's initial in the abbreviation: NB reaches
// NORTH BAY, but NRTHY (gaps of 4 or less) does not, having no B.
func TestMatchInitials(t *testing.T) {
	names := []string{"NORTH BAY"}
	if got := Match("NRTHY", names, nil, nil); len(got) != 0 && got[0].Rule != Fuzzy {
		t.Errorf("NRTHY reached NORTH BAY via %v", got[0].Rule)
	}
	if got := Match("NRTHBY", names, nil, nil); len(got) == 0 || got[0].Rule != Subsequence {
		t.Errorf("NRTHBY = %+v, want NORTH BAY via subsequence", got)
	}
}
