# zipcity

Encoding US zip code to city mappings efficiently for use in address parsers

## Copyright and License

Copyright 2026 Poetic Systems

Unless otherwise specified all code and related artifacts in this repository are
made available under the Apache 2 License. See the [license](./LICENSE.md) for
details.

### Data

Data used to build this repository is derived from freely available sources and
is treated as a software dependency, licensed according to it's original terms.

Zip / Postal Code data is from
[Geonames](https://download.geonames.org/export/zip/readme.txt) and liscensed
under a Creative Commons Attribution 4.0 License.

The known city abbreviations (`internal/cityabbrev/known.tsv`) are derived from
the [GeoNames](https://www.geonames.org/) gazetteer export
([readme](https://download.geonames.org/export/dump/readme.txt)), also licensed
under a Creative Commons Attribution 4.0 License.

[US Census Bureau Tiger Line/Shapefiles](https://www.census.gov/geographies/mapping-files/time-series/geo/tiger-line-file.html)
are available without cost because
[the U.S. government releases these publications into the public domain](https://www.census.gov/about/policies/open-gov.html).

## Purpose

### Address Parsing is Data Dependant

When building an address parser - such as
[go-projectusat](https://github.com/PortobelloAuth/go-projectusat) - it swiftly
becomes apparent that it is valuable to have a database of real postal codes,
municipalities, and street names. You don't have to look far to find commercial
address parsing, normalization, and verification services. It is significantly
more difficult to find open source libraries that can do the same. Address
parsing is hard (even when you're trying to follow a standard like
[USPS Pub 28](https://pe.usps.com/text/pub28/welcome.htm) or
[Project US@](https://asapnet.org/wp-content/uploads/2022/03/Project_US_FINAL_Technical_Specification_Version_1.0.pdf).)

One of the more difficult challenges in address parsing is dealing with
ambiguity in the address itself. Addresses are not a
[regular language](https://en.wikipedia.org/wiki/Regular_language) even within
the reduced scope of US addresses. In many cases determining how an address
should be parsed requires knowing what values are valid for specific elements of
the address. For instance:

```text
3253 W 9200 S WEST JORDAN UT 84088
```

Without knowing anything about cities in Utah, could be parsed as:

```go
PrimaryNumber:       "3253",
Predirectional:      "W",
StreetName:          "9200",
StreetSuffix:        "",
Postdirectional:     "S",
SecondaryDesignator: "",
SecondaryNumber:     "",
City:                "WEST JORDAN",
Region:              "UT",
Postal:              "84088",
Country:             "",
```

Or:

```go
PrimaryNumber:       "3253",
Predirectional:      "W",
StreetName:          "9200",
StreetSuffix:        "",
Postdirectional:     "SW",
SecondaryDesignator: "",
SecondaryNumber:     "",
City:                "JORDAN",
Region:              "UT",
Postal:              "84088",
Country:             "",
```

Or even:

```go
PrimaryNumber:       "3253",
Predirectional:      "W",
StreetName:          "9200",
StreetSuffix:        "",
Postdirectional:     "",
SecondaryDesignator: "",
SecondaryNumber:     "",
City:                "SOUTHWEST JORDAN",
Region:              "UT",
Postal:              "84088",
Country:             "",
```

A similar problem occurs with addresses like

```text
123 E ST IDAHO FALLS ID 83402
```

where it is not clear whether "E ST" means "EAST ST" or the alphabetical "E ST".
Similar problems can occur in cites like "ST PAUL, MN", where "ST" means "Saint"
as part of the city name, not "Street" as the street suffix. In each case,
determining the correct interpretation of address components is data dependent.

### Addresses Can Be Associated With People

People live at addresses. In the Project US@ case, those people are patients.
Calling a service to validate an address is therefore sharing personal health
information with that service in a way that could reveal sensitive data such as
where a patient is recieving treatment. Nearly every entity in healthcare will
need to validate a patient's address at some point - potentially quite
frequently as part of records exchange.

### Calling a Service is Expensive

In order to maintain functionality, services are required to throttle access
and, generally, charge for different rate limts. By their very nature, services
cost network bandwidth and latency to call. Caching results is common, but
presents it's own set of privacy and security concerns.

### This Library's Approach

If we can sufficiently compress the needed data it can be distributed with the
parser and kept in memory. This eliminates both network latency and service cost
concerns. It also protects patient privacy because there is no additional
network request to log.

By converting indicies of street, city, region, and zip code data in to bloom
filters we can significantly reduce the size of the data needed to determine a
valid street name or city name for a given zip code or city-region tuple. This
library, as a pre-build code generation process, processes its input data in to
bloom filters which are then serialized in to relatively small binary files that
can be efficiently committed to and distributed with the library. These files
are embedded via `go:embed` during the build process so they are both stored and
distributed as efficiently as possible and readily available for use by the
library immediately.

The current version of this library is built from the US Census Bureau's TIGER
files and Geonames postal code csv files. Where the Census Bureau has an address
range with a Zip code, we associate it with the street names also associated
with that range. If the street has an associated city (a place) we also use that
association. Where these direct associations do not exist we infer them from
shared faces, county level zip codes, and the city associated with the zip
code's post office. While we have tried to be thorough and compensate for gaps
and differences in the underlying data, it is expected that users will discover
some errors.

## Building the Data

The data-producing steps in this repository are Go programs carrying
`//go:build ignore`, so they never enter the build graph of the released library
and are run explicitly:

```sh
go run internal/bloomgenerator/bloomgenerator.go
go run internal/tigerfixture/build/generate.go
go run internal/cityabbrev/build/generate.go
```

Run them from the module root. None is needed to build or use the library —
the compiled filters, the test fixtures and the abbreviation table are committed.

### The bloom filters

`internal/bloomgenerator/bloomgenerator.go` downloads what it needs and writes
`generated/compiled_filter/`, which the library embeds.

- **Inputs**, cached on disk and re-used across runs: the Census Bureau TIGER
  files under `./data/us_census_tiger/`, and the GeoNames postal code exports
  under `./data/geonames/`. The first run fetches several gigabytes of TIGER
  files; later runs only fetch what is missing.
- **A required file that will not load stops the run.** Every file the Census
  Bureau's own index lists must be present and readable, and an archive holding
  no files counts as unreadable — a request is sometimes answered with a 200 and
  an HTML error page, which would otherwise read as a county with no records.
  Unreadable cached files are deleted so the next run fetches them again, and
  all the failures are reported together. A file the Census Bureau does not
  publish never reaches that list, so it is not a failure.
- **`zip-city-names.tsv` is embedded too.** It is the ZIP Code to city name
  relation, in a form that can be read out rather than only asked: one line
  per ZIP Code and state, then the names seen in that state, spelled the way
  `CheckZipAndCity` and `CitiesKnownFor(zip)` both key them.
  `CheckZipAndCity` answers exactly off this table — there is no zip-city
  filter to ask instead — and `CitiesKnownFor(zip)` reads it back for a
  caller holding a ZIP Code and no city: a starting point, a list of names
  we have seen, not the cities in it. It costs about 1.2 MB next to the
  street filters. See poetic-systems/zipcity#17, #55.

### The known city abbreviations

`internal/cityabbrev/build/generate.go` writes `internal/cityabbrev/known.tsv`,
the table behind the `known` rule of `CitiesMatching` and
`CitiesMatchingStreet`. See poetic-systems/zipcity#83 and
PortobelloAuth/go-projectusat#262.

- **Where it comes from.** The GeoNames gazetteer export for the US
  (`US.zip`, and `alternatenames/US.zip` for the names), CC BY 4.0. GeoNames
  tags some alternate names with the pseudo-language `abbr` (`NYC`, `BK`,
  `Phila`) and flags others as short and colloquial (`KCMO`, `Salt Lake`).
  Those rows, for populated places, are the seed. The current table was built
  from files fetched 2026-12-20 (UTC), and its header records that date. The
  files are cached under `./data/geonames/dump/` (or `-dir`) and only fetched
  when missing.
- **What it does.** Each row is a state, an abbreviation and a city zipcity
  has seen in that state, all spelled as `bloomkeys.City` spells them. A row
  is kept only if the place resolves to such a city (by its name, ASCII name or
  short English name, so New York City is `NEW YORK`), the abbreviation is
  letters and spaces and shorter than the city, and it is neither a state code
  nor a city of its own in the state. `NY` (New York City) and `LA` (Los
  Angeles) are in GeoNames and dropped as state codes. A city the table names
  for the caller's state is offered with rule `known`, ranked ahead of
  initialism, words, subsequence and fuzzy. Consulting it is best effort and
  optional: `zipcity.WithoutKnownAbbreviations()` leaves it out.
- **Limitations.** It is about twenty rows, not an authoritative list, and no
  such list is freely available. Colloquial coverage is thin: `BKLYN`, `BX`,
  `SI` and `PHILLY` are not in it (the subsequence rule still reaches
  `BKLYN`), and `LA` is a state code. A row is only as good as the volunteer
  edit behind it. Abbreviations can mean different cities in different states
  (`KCK` and `KCMO`), which state scoping handles; within a state the table
  says what GeoNames says. Attribution to GeoNames is required wherever the
  table is redistributed.

### The test fixtures

`internal/tigerfixture/build/generate.go` writes the TIGER slice under
`internal/ustigerline/testdata/us_census_tiger/` that `ustigerline`'s tests
read. It builds one connected slice of a single county — faces, then the edges
they bound, then the names and address ranges for those edges — because the
readers exist to follow the joins between the files, and a fixture that breaks a
join tests nothing.

It reads from the same `./data/us_census_tiger/` cache and downloads nothing, so
the county's files have to be there already.

## Notable Mitigated Issues

1. At times TIGER files on the Census Bureau's FTP site return an error page
   with a 200 status code instead of the listed TIGER file. Bloom filter
   generation should fail if any index page or file fails in this manner.

2. There are no address range files for the Marshall Islands and the Northern
   Marianas Islands. This is a deliberate choice by the Census Bureau because
   their data does not support the files existing. We compensate for this with
   zip code data from Geonames.

3. A published file can carry a row that is simply wrong, and a wrong row is
   more expensive than a missing one. In `TIGER2025/ADDR/tl_2025_02100_addr.zip`
   — Haines Borough, Alaska — the address range `ARID 40027724370979`
   (`TLID 190961593`, `SIDE R`, house numbers 401–499, on Allen Rd, alternately
   Menaker Rd) names `ZIP 81087`. That is Vilas, Colorado, about 2,300 miles
   from Haines. It is the 192nd of the 348 records in the `.dbf`, counting the
   first record as 1; a viewer that counts the field header as a line calls it
   line 193.

   The other 347 records agree with GeoNames or say nothing — 344 name 99827 and
   3 name no ZIP Code — so this single row is the borough's only dissent.
   Because a sole-ZIP-Code inference is refused on the first disagreement
   (`internal/areazip`), the whole of Haines Borough loses it. That is
   deliberate: we would rather give a caller no answer than a wrong one. It is
   recorded here so the cost of the row is visible, and so it can be reported to
   the Census Bureau.

4. TIGER files sometimes report Spanish prefixes as non-Spanish English variants
   that share a spelling or abbreviation. TIGER reports "Canal de Riego" in
   Puerto Rico with the prefix "Cnl" and indicates that it is an English prefix
   type - with no regard for the location or text of the rest of the street
   name.

   This is relatively harmless for "Canal", which is spelled the same in both
   languages. This is similarly true for "Plaza". "Ct" shows up as a prefix in
   Puerto Rico as well in a way that looks like it actually should be treated as
   "Court" (within a development.)

   It is more problematic for the "Avenue" / "Avenida" pair, which both are
   abbreviated "Ave". It appears when a street name like "Avenida Santiago
   Vivaldi" is ingested, it is frequently shortened to "Ave Santiago Vivaldi"
   before the prefix type is determined (possibly by local authorities providing
   data to the Census Bureau.) When the TIGER text parsing engine evaluates the
   token "Ave", the English prefix is matched. This problem is not consistent
   across all street names with this prefix, so it appears to depend on when the
   "Ave" abbreviation was applied. (Conversely, in Puerto Rico some streets show
   up with the abbreviated English prefix "Blvd" or the full version "Boulevard"
   instead of the Spanish "Bulevar", which appears to be correct - and
   documented in USPS Pub 28 / Project US@.)

   For Puerto Rico we recognize that Spanish is the primary legal language for
   street names and assume that the Spanish full text prefix is actually
   correct. This would be correct the vast majority of the time (we haven't
   observed any counter-examples.) However, there are examples of this collision
   occurring in areas of the country that do not use Spanish as the primary
   language for street names, but have a sufficient Spanish influence that
   Spanish street names do occur. Defaulting to Spanish in these cases could
   likely still be correct much of the time, but it would incorrectly represent
   street names like "Avenue of the Americas" or "Avenue C". Instead,
   exclusively for the collision between the prefixes "Avenue" and "Avenida", we
   match the text of the full street name against a regular expression that
   recognizes many indicators of a Spanish street name and use that to decide.

   A longer term strategy may employ a small language model to analyze the
   street name, an API call to Open Street Map (or similar) during bloom filter
   generation, or some other data source to allow us to determine the correct
   full prefix text for the street name to add to the bloom filter.
