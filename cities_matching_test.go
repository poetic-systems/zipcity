package zipcity_test

import (
	"testing"

	"github.com/poetic-systems/zipcity"
	"github.com/poetic-systems/zipcity/internal/cityabbrev"
)

func TestCitiesMatching(t *testing.T) {
	zc, err := zipcity.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ state, abbr, want string }{
		{"NY", "NY", "NEW YORK"},
		{"CA", "LA", "LOS ANGELES"},
		{"NY", "BKLYN", "BROOKLYN"},
		{"CA", "GLNDALE", "GLENDALE"},
	} {
		got := zc.CitiesMatching(tc.state, tc.abbr)
		t.Logf("%s %s -> %v", tc.state, tc.abbr, got[:min(len(got), 5)])
		found := false
		for _, c := range got {
			found = found || c.City == tc.want
		}
		if !found {
			t.Errorf("CitiesMatching(%s,%s) missing %s", tc.state, tc.abbr, tc.want)
		}
	}
}

func TestCitiesMatchingKnown(t *testing.T) {
	zc, err := zipcity.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		state, abbr, want string
		rule              cityabbrev.Rule
	}{
		{"NY", "NYC", "NEW YORK", cityabbrev.Known},
		{"NY", "BK", "BROOKLYN", cityabbrev.Known},
		{"NY", "NY", "NEW YORK", cityabbrev.Initialism}, // the state code is not in the Known table
	} {
		got := zc.CitiesMatching(tc.state, tc.abbr)
		if len(got) == 0 || got[0].City != tc.want || got[0].Rule != tc.rule {
			t.Errorf("CitiesMatching(%s,%s) = %v, want first %s via %s", tc.state, tc.abbr, got[:min(len(got), 3)], tc.want, tc.rule)
		}
	}

	off, err := zipcity.New(zipcity.WithoutKnownAbbreviations())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range off.CitiesMatching("NY", "NYC") {
		if c.Rule == cityabbrev.Known || c.City == "NEW YORK" {
			t.Errorf("WithoutKnownAbbreviations: CitiesMatching(NY,NYC) offered %v", c)
		}
	}
	if got := off.CitiesMatching("NY", "BK"); len(got) == 0 || got[0].City != "BROOKLYN" || got[0].Rule != cityabbrev.Subsequence {
		t.Errorf("WithoutKnownAbbreviations: CitiesMatching(NY,BK) = %v, want BROOKLYN via subsequence", got[:min(len(got), 3)])
	}
}

func BenchmarkCitiesMatching(b *testing.B) {
	zc, err := zipcity.New()
	if err != nil {
		b.Fatal(err)
	}
	zc.CitiesMatching("CA", "GLNDALE") // build the index
	b.ResetTimer()
	for range b.N {
		zc.CitiesMatching("CA", "GLNDALE")
	}
}

func BenchmarkCitiesMatchingFuzzyFallback(b *testing.B) {
	zc, err := zipcity.New()
	if err != nil {
		b.Fatal(err)
	}
	zc.CitiesMatching("CA", "GLNEDALE") // build the index
	b.ResetTimer()
	for range b.N {
		zc.CitiesMatching("CA", "GLNEDALE") // transposition: only Fuzzy reaches it
	}
}

func TestCitiesMatchingStreet(t *testing.T) {
	zc, err := zipcity.New()
	if err != nil {
		t.Fatal(err)
	}
	// Same ranking as CitiesMatching when there is no street to ask about.
	if got, want := zc.CitiesMatchingStreet("CA", "LA", ""), zc.CitiesMatching("CA", "LA"); len(got) != len(want) || got[0] != want[0] {
		t.Errorf("empty street changed the result: %v vs %v", got[:1], want[:1])
	}

	// HOLLYWOOD BLVD is in LOS ANGELES, not in LAKE ARROWHEAD, though both
	// are initialisms of LA.
	got := zc.CitiesMatchingStreet("CA", "LA", "HOLLYWOOD BLVD")
	found := map[string]bool{}
	for _, c := range got {
		found[c.City] = c.StreetFound
	}
	if !found["LOS ANGELES"] || found["LAKE ARROWHEAD"] {
		t.Errorf("StreetFound LOS ANGELES=%v LAKE ARROWHEAD=%v, want true/false", found["LOS ANGELES"], found["LAKE ARROWHEAD"])
	}

	// The street breaks ties within a rule; it never lifts a weaker rule over
	// a stronger one.
	got = zc.CitiesMatchingStreet("CA", "LA", "NORTH SHORE")
	seenMiss := false
	for i, c := range got {
		if i > 0 && c.Rule < got[i-1].Rule {
			t.Fatalf("rule order broken at %s: %v after %v", c.City, c.Rule, got[i-1].Rule)
		}
		if i > 0 && c.Rule == got[i-1].Rule && c.StreetFound && !got[i-1].StreetFound {
			t.Fatalf("StreetFound %s ranked after a same-rule candidate without it", c.City)
		}
		seenMiss = seenMiss || !c.StreetFound
	}
	if !seenMiss {
		t.Error("expected NORTH SHORE to miss some LA candidate")
	}

	// NY: the initialism NEW YORK stays first whatever the street says, and
	// NORTH BAY is no longer reached through a 6-letter gap.
	for _, c := range zc.CitiesMatchingStreet("NY", "NY", "E 30 STREET") {
		if c.City == "NORTH BAY" {
			t.Errorf("NY reached NORTH BAY via %v", c.Rule)
		}
	}
	if got := zc.CitiesMatchingStreet("NY", "NY", "E 30 STREET"); len(got) == 0 || got[0].City != "NEW YORK" {
		t.Errorf("NY: got %+v, want NEW YORK first", got)
	}
}

func BenchmarkCitiesMatchingStreet(b *testing.B) {
	zc, err := zipcity.New()
	if err != nil {
		b.Fatal(err)
	}
	for _, bc := range []struct{ name, abbr, street string }{
		{"initialism", "LA", "HOLLYWOOD BLVD"},
		{"fuzzy-street-found", "GLNEDALE", "BRAND BLVD"},
		{"fuzzy-street-nowhere", "GLNEDALE", "NO SUCH STREET"},
	} {
		zc.CitiesMatchingStreet("CA", bc.abbr, bc.street) // build the indexes
		b.Run(bc.name, func(b *testing.B) {
			for range b.N {
				zc.CitiesMatchingStreet("CA", bc.abbr, bc.street)
			}
		})
	}
	b.Run("fuzzy-ungated", func(b *testing.B) {
		for range b.N {
			zc.CitiesMatching("CA", "GLNEDALE")
		}
	})
}

// Fuzzy runs on the cities the street was found in; only a street found
// nowhere (and no other rule reaching anything) falls back to every city.
func TestCitiesMatchingStreetGatesFuzzy(t *testing.T) {
	zc, err := zipcity.New()
	if err != nil {
		t.Fatal(err)
	}
	if got := zc.CitiesMatching("CA", "GLNEDALE"); len(got) == 0 {
		t.Fatal("precondition: ungated fuzzy should reach GLENDALE")
	}
	got := zc.CitiesMatchingStreet("CA", "GLNEDALE", "NO SUCH STREET")
	if len(got) == 0 || got[0].City != "GLENDALE" || got[0].StreetFound {
		t.Errorf("street found nowhere: got %+v, want ungated fuzzy GLENDALE, not StreetFound", got)
	}
	got = zc.CitiesMatchingStreet("CA", "GLNEDALE", "BRAND BLVD")
	if len(got) == 0 || got[0].City != "GLENDALE" || !got[0].StreetFound {
		t.Errorf("BRAND BLVD: got %+v, want GLENDALE StreetFound first", got)
	}
}
