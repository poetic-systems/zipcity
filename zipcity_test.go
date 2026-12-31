package zipcity_test

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"testing"

	"github.com/poetic-systems/zipcity"
)

var filesFilterFS = func() (fs.FS, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	datadir := path.Join(cwd, "generated/embedded_filter")
	fmt.Printf("Standard filesystem Data dir: %q\n", datadir)
	dirfs := os.DirFS(datadir)
	return dirfs, nil
}

var testData = []struct {
	Street string
	City   string
	State  string
	Zip    string
}{
	{"BLUE RIDGE DR", "MARTINEZ", "CA", "94553"},
	{
		Street: "W 200 N",
		City:   "NORTH SALT LAKE",
		State:  "UT",
		Zip:    "84054",
	},
	{
		Street: "CALLE LOIZA",
		City:   "San Juan",
		State:  "PR",
		Zip:    "00909",
	},
	{
		Street: "CALLE LOÍZA",
		City:   "San Juan",
		State:  "PR",
		Zip:    "00909",
	},
	{
		Street: "CALLE LOIZA",
		City:   "San Juan",
		State:  "PR",
		Zip:    "00913",
	},
	{
		Street: "CALLE LOÍZA",
		City:   "San Juan",
		State:  "PR",
		Zip:    "00913",
	},
	{
		Street: "W 200 N",
		City:   "NORTH SALT LAKE",
		State:  "UT",
		Zip:    "84054",
	},
	{

		Street: "W 9000 S",
		City:   "West Jordan",
		State:  "UT",
		Zip:    "84088",
	},
	{
		Street: "W Fox Park Dr",
		City:   "West Jordan",
		State:  "UT",
		Zip:    "84088",
	},
	// {
	// 	Street: "Fox Park Dr",
	// 	City:   "West Jordan",
	// 	State:  "UT",
	// 	Zip:    "84088",
	// },
	{
		Street: "W 9200 S",
		City:   "West Jordan",
		State:  "UT",
		Zip:    "84088",
	},
	{
		Street: "9200 S",
		City:   "West Jordan",
		State:  "UT",
		Zip:    "84088",
	},
	{
		Street: "Pleasant Hill Rd",
		City:   "Pleasant Hill",
		State:  "CA",
		Zip:    "94523",
	},
	{
		Street: "pleasant hill rd",
		City:   "pleasant hill",
		State:  "ca",
		Zip:    "94523",
	},
	{
		Street: "The Alameda",
		City:   "San Jose",
		State:  "CA",
		Zip:    "95126",
	},
	{
		Street: "The Alameda",
		City:   "San José",
		State:  "CA",
		Zip:    "95126",
	},
	{
		Street: "Chalan Tun Herman Pan",
		City:   "DanDan",
		State:  "MP",
		Zip:    "96950",
	},
	// The same street under the name the post office delivers it as. TIGER
	// puts this side in the village of DanDan, and while the city-street
	// relation only took the TIGER place when there was one, SAIPAN — the
	// postal city GeoNames names for 96950 — was dropped for every street in
	// an incorporated place on the island. The postal city and the place are
	// both names a caller writes, so the generator now keys both. See
	// poetic-systems/zipcity#59.
	{
		Street: "Chalan Tun Herman Pan",
		City:   "Saipan",
		State:  "MP",
		Zip:    "96950",
	},
}

type ZipAndCity struct {
	Zip  string
	City string
}

func TestCheckZipAndCity(t *testing.T) {
	testcases := slices.Collect(func(yield func(ZipAndCity) bool) {
		for _, td := range testData {
			if !yield(ZipAndCity{
				Zip:  td.Zip,
				City: td.City,
			}) {
				return
			}
		}
	})

	zc, err := zipcity.New(zipcity.WithFilterFS(filesFilterFS))
	if err != nil {
		t.Fatalf("Error creating ZipCity instance: %s", err)
	}

	for _, tc := range testcases {
		found, err := zc.CheckZipAndCity(tc.Zip, tc.City)
		if err != nil {
			t.Fatalf("Error checking zip: '%s' and city: '%s': %s", tc.Zip, tc.City, err)
		}

		if !found {
			t.Fatalf("Expected zip: '%s' and city: '%s' to be found", tc.Zip, tc.City)
		}
	}
}

type ZipAndStreet struct {
	Zip    string
	Street string
}

func TestCheckZipAndStreet(t *testing.T) {
	testcases := slices.Collect(func(yield func(ZipAndStreet) bool) {
		for _, td := range testData {
			if !yield(ZipAndStreet{
				Zip:    td.Zip,
				Street: td.Street,
			}) {
				return
			}
		}
	})

	zc, err := zipcity.New(zipcity.WithFilterFS(filesFilterFS))
	if err != nil {
		t.Fatalf("Error creating ZipCity instance: %s", err)
	}

	for _, tc := range testcases {
		found, err := zc.CheckZipAndStreet(tc.Zip, tc.Street)
		if err != nil {
			t.Fatalf("Error checking zip: '%s' and street: '%s': %s", tc.Zip, tc.Street, err)
		}

		if !found {
			t.Fatalf("Expected zip: '%s' and street: '%s' to be found", tc.Zip, tc.Street)
		}
	}
}

type CityStateAndStreet struct {
	City   string
	State  string
	Street string
}

func TestCheckCityStateAndStreet(t *testing.T) {
	testcases := slices.Collect(func(yield func(CityStateAndStreet) bool) {
		for _, td := range testData {
			if !yield(CityStateAndStreet{
				City:   td.City,
				State:  td.State,
				Street: td.Street,
			}) {
				return
			}
		}
	})

	zc, err := zipcity.New(zipcity.WithFilterFS(filesFilterFS))
	if err != nil {
		t.Fatalf("Error creating ZipCity instance: %s", err)
	}

	for _, tc := range testcases {
		found, err := zc.CheckCityStateAndStreet(tc.City, tc.State, tc.Street)
		if err != nil {
			t.Fatalf("Error checking city: '%s' state: '%s' and street: '%s': %s", tc.City, tc.State, tc.Street, err)
		}

		if !found {
			t.Fatalf("Expected city: '%s' state: '%s' and street: '%s' to be found", tc.City, tc.State, tc.Street)
		}
	}
}

func TestMatchStreet(t *testing.T) {
	// A Bloom filter can only promise the keys it holds, so, like the
	// Check tests above, these assert presence and never absence: a
	// regeneration is free to answer yes to a variant that is not there.
	// Asked is deterministic regardless of which variants a filter says yes
	// to: an exact hit never tries a variant (Asked 1), and a street with no
	// directional on either end tries all eight Pub 28 directionals on both
	// ends (Asked 1+2*8).
	const variantsAsked = 1 + 2*8

	cases := []struct {
		Street    string
		City      string
		State     string
		Zip       string
		Want      zipcity.Match
		WantAsked int
	}{
		{"W Fox Park Dr", "West Jordan", "UT", "84088", zipcity.Match{Exact: true}, 1},
		// TIGER attaches the W that a caller who knows the street as Fox
		// Park Dr does not have (#4).
		{"Fox Park Dr", "West Jordan", "UT", "84088", zipcity.Match{Variants: []string{"W FOX PARK DR"}}, variantsAsked},
		// A street already carrying a directional on one side is only tried
		// with one on the other.
		{"9200 S", "West Jordan", "UT", "84088", zipcity.Match{Exact: true}, 1},
		{"M St", "Washington", "DC", "20002", zipcity.Match{Variants: []string{"M ST NE"}}, variantsAsked},
	}

	zc, err := zipcity.New(zipcity.WithFilterFS(filesFilterFS))
	if err != nil {
		t.Fatalf("Error creating ZipCity instance: %s", err)
	}

	for _, tc := range cases {
		got, err := zc.MatchZipAndStreet(tc.Zip, tc.Street)
		if err != nil {
			t.Fatal(err)
		}
		if !holds(got, tc.Want) {
			t.Fatalf("Expected zip: '%s' and street: '%s' to match %+v, got %+v", tc.Zip, tc.Street, tc.Want, got)
		}
		if got.Asked != tc.WantAsked {
			t.Fatalf("Expected zip: '%s' and street: '%s' to have Asked %d, got %d", tc.Zip, tc.Street, tc.WantAsked, got.Asked)
		}
	}
	city, err := zc.MatchCityStateAndStreet("Washington", "DC", "M St")
	if err != nil {
		t.Fatal(err)
	}
	if !holds(city, zipcity.Match{Variants: []string{"M ST NE", "M ST SE", "M ST NW", "M ST SW"}}) {
		t.Fatalf("Expected every quadrant of M ST in Washington DC, got %+v", city)
	}
	if city.Asked != variantsAsked {
		t.Fatalf("Expected M St in Washington DC to have Asked %d, got %d", variantsAsked, city.Asked)
	}
}

// TestMatchCacheSizeNegativeDisablesCache checks that a negative
// WithMatchCacheSize does not break MatchZipAndStreet or
// MatchCityStateAndStreet — it only disables their memoization, which
// internal/matchcache tests directly.
func TestMatchCacheSizeNegativeDisablesCache(t *testing.T) {
	zc, err := zipcity.New(zipcity.WithFilterFS(filesFilterFS), zipcity.WithMatchCacheSize(-1))
	if err != nil {
		t.Fatalf("Error creating ZipCity instance: %s", err)
	}

	for _, td := range testData[:2] {
		for range 2 {
			got, err := zc.MatchZipAndStreet(td.Zip, td.Street)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Exact && len(got.Variants) == 0 {
				t.Fatalf("Expected zip: '%s' and street: '%s' to be found", td.Zip, td.Street)
			}

			if _, err := zc.MatchCityStateAndStreet(td.City, td.State, td.Street); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// TestFalsePositiveRate pins the rates the checked-in filters were built
// with, so a caller weighing a Match's Asked against one is weighing the
// right number.
func TestFalsePositiveRate(t *testing.T) {
	if zipcity.ZipStreetFalsePositiveRate != 0.00075 {
		t.Fatalf("ZipStreetFalsePositiveRate = %v, want 0.00075", zipcity.ZipStreetFalsePositiveRate)
	}
	if zipcity.CityStreetFalsePositiveRate != 0.00075 {
		t.Fatalf("CityStreetFalsePositiveRate = %v, want 0.00075", zipcity.CityStreetFalsePositiveRate)
	}
}

// holds reports whether got carries everything want promises.
func holds(got, want zipcity.Match) bool {
	if want.Exact && !got.Exact {
		return false
	}
	for _, v := range want.Variants {
		if !slices.Contains(got.Variants, v) {
			return false
		}
	}
	return true
}

type StateAndCity struct {
	State string
	City  string
}

func TestCitiesKnownFor(t *testing.T) {
	testcases := []struct {
		Zip  string
		Want []StateAndCity
	}{
		{"09001", []StateAndCity{{"AE", "APO"}}},
		// Straddles a state line: each name under its own state, states in order
		{"42223", []StateAndCity{{"KY", "FORT CAMPBELL"}, {"KY", "FORT CAMPBELL NORTH"}, {"TN", "CLARKSVILLE"}}},
		{"00000", nil},
		{"2017", nil},
	}

	zc, err := zipcity.New(zipcity.WithFilterFS(filesFilterFS))
	if err != nil {
		t.Fatalf("Error creating ZipCity instance: %s", err)
	}

	for _, tc := range testcases {
		var got []StateAndCity
		for state, city := range zc.CitiesKnownFor(tc.Zip) {
			got = append(got, StateAndCity{state, city})
		}
		if !slices.Equal(got, tc.Want) {
			t.Errorf("CitiesKnownFor(%q) = %v, want %v", tc.Zip, got, tc.Want)
		}
	}
}

// CitiesRecommendedFor prefers the GeoNames city, then the USPS delivery
// unit, then a sole TIGER place. The cases exercise each tier, plus the
// no-guess branch.
func TestCitiesRecommendedFor(t *testing.T) {
	testcases := []struct {
		Zip  string
		Want []StateAndCity
	}{
		// GeoNames and USPS agree.
		{"10451", []StateAndCity{{"NY", "BRONX"}}},
		{"09001", []StateAndCity{{"AE", "APO"}}},
		// GeoNames leads: DILLON is the delivering office's town,
		// GLEN is the preferred city.
		{"59732", []StateAndCity{{"MT", "GLEN"}}},
		// GeoNames leads over several TIGER places.
		{"00613", []StateAndCity{{"PR", "ARECIBO"}}},
		// One TIGER place and no USPS or GeoNames name: the sole place.
		{"00565", []StateAndCity{{"PR", "GUAYANILLA"}}},
		// Several TIGER places and no USPS or GeoNames name: no guess.
		{"00634", nil},
		{"00000", nil},
	}

	zc, err := zipcity.New(zipcity.WithFilterFS(filesFilterFS))
	if err != nil {
		t.Fatalf("Error creating ZipCity instance: %s", err)
	}

	for _, tc := range testcases {
		var got []StateAndCity
		for state, city := range zc.CitiesRecommendedFor(tc.Zip) {
			got = append(got, StateAndCity{state, city})
		}
		if !slices.Equal(got, tc.Want) {
			t.Errorf("CitiesRecommendedFor(%q) = %v, want %v", tc.Zip, got, tc.Want)
		}
	}
}

// CheckZipAndCity is now an exact slices.Contains over the same table
// CitiesKnownFor reads, so a name that is not in the table for a ZIP Code
// is false, not merely unlikely: there is no false positive rate left to
// allow for. Under the old filter this pair would have come back false
// 99.5% of the time; now it is always false.
func TestCheckZipAndCityExact(t *testing.T) {
	zc, err := zipcity.New(zipcity.WithFilterFS(filesFilterFS))
	if err != nil {
		t.Fatalf("Error creating ZipCity instance: %s", err)
	}

	found, err := zc.CheckZipAndCity("84088", "Nowhereville")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Fatalf("Expected zip: '84088' and city: 'Nowhereville' not to be found")
	}
}

func TestZipsKnownFor(t *testing.T) {
	zc, err := zipcity.New(zipcity.WithFilterFS(filesFilterFS))
	if err != nil {
		t.Fatalf("Error creating ZipCity instance: %s", err)
	}

	got := slices.Collect(zc.ZipsKnownFor("UT", "West Jordan"))
	if !slices.Contains(got, "84088") {
		t.Errorf("ZipsKnownFor(UT, West Jordan) = %v, want it to contain 84088", got)
	}

	// A city nothing was seen for yields nothing.
	if got := slices.Collect(zc.ZipsKnownFor("UT", "Nowhereville")); got != nil {
		t.Errorf("ZipsKnownFor(UT, Nowhereville) = %v, want nothing", got)
	}

	// West Palm Beach and Palm Beach are both known in Florida, and neither
	// ZIP Code list is empty, but they are different places: no ZIP Code
	// carries both names.
	westPalmBeach := slices.Collect(zc.ZipsKnownFor("FL", "West Palm Beach"))
	palmBeach := slices.Collect(zc.ZipsKnownFor("FL", "Palm Beach"))
	if len(westPalmBeach) == 0 || len(palmBeach) == 0 {
		t.Fatalf("ZipsKnownFor(FL, West Palm Beach) = %v, ZipsKnownFor(FL, Palm Beach) = %v, want both non-empty", westPalmBeach, palmBeach)
	}
	for _, zip := range palmBeach {
		if slices.Contains(westPalmBeach, zip) {
			t.Errorf("%q is in both ZipsKnownFor(FL, West Palm Beach) and ZipsKnownFor(FL, Palm Beach)", zip)
		}
	}
}

// ZipsKnownFor is CitiesKnownFor read the other way: every code it yields
// for a city and state must itself yield that city under that state.
func TestZipsKnownForRoundTripsWithCitiesKnownFor(t *testing.T) {
	zc, err := zipcity.New(zipcity.WithFilterFS(filesFilterFS))
	if err != nil {
		t.Fatalf("Error creating ZipCity instance: %s", err)
	}

	for zip := range zc.ZipsKnownFor("UT", "West Jordan") {
		found := false
		for state, city := range zc.CitiesKnownFor(zip) {
			if state == "UT" && city == "WEST JORDAN" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("ZipsKnownFor(UT, West Jordan) yielded %q, but CitiesKnownFor(%q) does not carry WEST JORDAN under UT", zip, zip)
		}
	}
}

// Answers from the embedded TIGER-generated filter: MOUNT ZION and MONTANA SKY
// are real names, so MT beside each supports the matching reading. (MONTANA
// TREASURE is not in the data yet; see the review on zipcity#79.)
func TestConflictedAbbreviationReadings(t *testing.T) {
	zc, err := zipcity.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ word, prev, next, want string }{
		{"MT", "", "ZION", "MOUNT"},
		{"MT", "", "SKY", "MONTANA"},
	} {
		got, err := zc.ConflictedAbbreviationReadings(tc.word, tc.prev, tc.next)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, r := range got {
			found = found || r == tc.want
		}
		if !found {
			t.Errorf("Readings(%q, %q, %q) = %v, want it to include %q", tc.word, tc.prev, tc.next, got, tc.want)
		}
	}
}
