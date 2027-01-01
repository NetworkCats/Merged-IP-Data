package merger

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"merged-ip-data/internal/reader"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

func TestMergeDBIPCity(t *testing.T) {
	primary := (&MergedRecord{
		Country:  CountryRecord{ISOCode: "US", GeonameID: 6252001},
		Location: LocationRecord{HasCoordinates: true, Latitude: 37, Longitude: -97, AccuracyRadius: 1000, TimeZone: "America/Chicago"},
		ASN:      ASNRecord{Number: 64500},
		Proxy:    ProxyRecord{IsHosting: true},
	}).ToMMDBType()
	city := (&MergedRecord{
		Country:      CountryRecord{ISOCode: "US"},
		City:         CityRecord{Names: map[string]string{"en": "Austin"}},
		Subdivisions: []SubdivisionRecord{{Names: map[string]string{"en": "Texas"}}},
		Location:     LocationRecord{HasCoordinates: true, Latitude: 30, Longitude: -97.74},
	}).ToMMDBType()
	got, changed := mergeDBIP(primary, city)
	loc := got[keyLocation].(mmdbtype.Map)
	if !changed || placeName(got[keyCity].(mmdbtype.Map), "en") != "Austin" || placeName(firstSubdivision(got), "en") != "Texas" {
		t.Fatalf("missing city or state: %#v", got)
	}
	if loc[keyLatitude] != mmdbtype.Float64(30) || loc[keyLongitude] != mmdbtype.Float64(-97.74) || loc[keyAccuracyRadius] != nil || loc[keyTimeZone] != mmdbtype.String("America/Chicago") {
		t.Fatalf("wrong city location: %#v", loc)
	}
	for _, key := range []mmdbtype.String{keyCountry, keyASN, keyProxy} {
		if !primary[key].Equal(got[key]) {
			t.Errorf("changed %s", key)
		}
	}
	if primary[keyCity] != nil || city[keyLocation].(mmdbtype.Map)[keyTimeZone] != nil {
		t.Fatal("modified shared input")
	}
}

func TestMergeDBIPConflicts(t *testing.T) {
	for _, test := range []struct {
		name             string
		iso, state, city string
		want             bool
	}{
		{"different country", "CA", "Texas", "Austin", false},
		{"missing country", "", "Texas", "Austin", false},
		{"different state", "US", "California", "Austin", false},
		{"unknown state", "US", "", "Austin", false},
		{"missing city", "US", "Texas", "", false},
		{"matching state", "US", "texas", "Austin", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			primary := (&MergedRecord{Country: CountryRecord{ISOCode: "US"}, Subdivisions: []SubdivisionRecord{{ISOCode: "TX", Names: map[string]string{"en": "Texas"}}}}).ToMMDBType()
			var fallback MergedRecord
			mergedRecordFromDBIP(&reader.DBIPCityRecord{CountryCode: test.iso, State1: test.state, City: test.city}, &fallback)
			got, changed := mergeDBIP(primary, fallback.ToMMDBType())
			if changed != test.want || (got[keyCity] != nil) != test.want || !primary[keySubdivisions].Equal(got[keySubdivisions]) {
				t.Fatalf("merged = %#v, changed = %t", got, changed)
			}
		})
	}
}

// Run both readers against real MMDB trees. One DB-IP prefix spans two
// countries and a more specific primary city, another fills only half a gap.
func TestDBIPNetworkBoundaries(t *testing.T) {
	newTree := func() *mmdbwriter.Tree {
		tree, err := mmdbwriter.New(mmdbwriter.Options{DatabaseType: "test", IPVersion: 6, IncludeReservedNetworks: true})
		if err != nil {
			t.Fatal(err)
		}
		return tree
	}
	source := func(rows map[string]mmdbtype.Map) *reader.Reader {
		t.Helper()
		tree := newTree()
		for cidr, record := range rows {
			_, network, err := net.ParseCIDR(cidr)
			if err != nil {
				t.Fatal(err)
			}
			if err = tree.Insert(network, record); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(t.TempDir(), "source.mmdb")
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tree.WriteTo(file); err != nil {
			t.Fatal(err)
		}
		if err = file.Close(); err != nil {
			t.Fatal(err)
		}
		r, err := reader.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { r.Close() })
		return r
	}
	us := (&MergedRecord{Country: CountryRecord{ISOCode: "US"}}).ToMMDBType()
	geo := source(map[string]mmdbtype.Map{
		"10.0.0.0/25":   us,
		"10.0.0.64/26":  (&MergedRecord{Country: CountryRecord{ISOCode: "US"}, City: CityRecord{Names: map[string]string{"en": "Denver"}}}).ToMMDBType(),
		"10.0.0.128/25": (&MergedRecord{Country: CountryRecord{ISOCode: "CA"}}).ToMMDBType(),
		"2001:db8::/32": us,
	})
	city := mmdbtype.Map{"country_code": mmdbtype.String("US"), "city": mmdbtype.String("Austin")}
	dbip := source(map[string]mmdbtype.Map{"10.0.0.0/24": city, "2001:db8::/33": city, "10.1.0.0/24": city})
	m := Merger{tree: newTree(), geoLiteCity: &reader.GeoLite2CityReader{Reader: geo}}
	if err := m.processGeoLiteCityNetworks(); err != nil {
		t.Fatal(err)
	}
	if err := m.processDBIPReader(dbip); err != nil {
		t.Fatal(err)
	}
	for ip, want := range map[string]string{
		"10.0.0.1": "Austin", "10.0.0.65": "Denver", "10.0.0.129": "", "10.1.0.1": "Austin",
		"2001:db8::1": "Austin", "2001:db8:8000::1": "",
	} {
		_, data := m.tree.Get(net.ParseIP(ip))
		city, _ := data.(mmdbtype.Map)[keyCity].(mmdbtype.Map)
		if got := placeName(city, "en"); got != want {
			t.Errorf("%s: city = %q, want %q", ip, got, want)
		}
	}
}

func TestDBIPCityZoneRequiresUniqueMatch(t *testing.T) {
	m := Merger{cityZones: make(map[cityKey]string)}
	place := MergedRecord{
		Country:      CountryRecord{ISOCode: "US"},
		Subdivisions: []SubdivisionRecord{{Names: map[string]string{"en": "California"}}},
		City:         CityRecord{Names: map[string]string{"en": "Mountain View"}},
		Location:     LocationRecord{TimeZone: "America/Los_Angeles"},
	}
	key := cityKey{"US", "California", "Mountain View"}
	m.indexCityZone(&place)
	if m.cityZones[key] != "America/Los_Angeles" {
		t.Fatal("missing time zone for exact match")
	}
	for _, zone := range []string{"America/Chicago", "America/Los_Angeles"} {
		place.Location.TimeZone = zone
		m.indexCityZone(&place)
		if m.cityZones[key] != "" {
			t.Fatal("ambiguous time zone used")
		}
	}
}

func TestDBIPCityWithQQWryProvince(t *testing.T) {
	var record MergedRecord
	mergedRecordFromDBIP(&reader.DBIPCityRecord{CountryCode: "CN", State1: "Zhejiang", City: "Hangzhou"}, &record)
	city := record.ToMMDBType()
	for _, tc := range []struct{ province, city, want string }{
		{"浙江", "", "Hangzhou"},
		{"江苏", "", ""},
		{"浙江", "宁波", "Ningbo"},
	} {
		got, _ := applyChinaLocation(city, resolveChinaLocation(tc.province, tc.city))
		place, _ := got[keyCity].(mmdbtype.Map)
		if name := placeName(place, "en"); name != tc.want {
			t.Errorf("QQWry %s/%s returned %q, want %q", tc.province, tc.city, name, tc.want)
		}
	}
}
