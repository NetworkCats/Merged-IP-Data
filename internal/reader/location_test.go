package reader

import "testing"

func TestGeoLiteCoordinatesDistinguishMissingFromZero(t *testing.T) {
	var record GeoLite2CityRecord
	record.Location.TimeZone = "Etc/UTC"
	if !record.HasLocationData() {
		t.Fatal("timezone should count as location data")
	}
	if !record.HasGeoData() {
		t.Fatal("timezone-only GeoLite record should count as geo data")
	}
	if record.HasCity() {
		t.Fatal("timezone-only GeoLite record should not count as a city")
	}
	if record.HasCoordinates() {
		t.Fatal("missing coordinates should not be reported as present")
	}

	zero := 0.0
	record.Location.Latitude = &zero
	record.Location.Longitude = &zero
	lat, lon, ok := record.Coordinates()
	if !ok || lat != 0 || lon != 0 {
		t.Fatalf("Coordinates() = %v, %v, %v; want 0, 0, true", lat, lon, ok)
	}
}

func TestDBIPCoordinatesDistinguishMissingFromZero(t *testing.T) {
	var record DBIPCityRecord
	record.Timezone = "Etc/UTC"
	if !record.HasLocationData() {
		t.Fatal("timezone should count as location data")
	}
	if !record.HasGeoData() {
		t.Fatal("timezone-only DB-IP record should count as geo data")
	}
	if record.HasCoordinates() {
		t.Fatal("missing coordinates should not be reported as present")
	}

	zero := float32(0)
	record.Latitude = &zero
	record.Longitude = &zero
	lat, lon, ok := record.Coordinates()
	if !ok || lat != 0 || lon != 0 {
		t.Fatalf("Coordinates() = %v, %v, %v; want 0, 0, true", lat, lon, ok)
	}
}

func TestGeoLiteCityCoverage(t *testing.T) {
	var r GeoLite2CityRecord
	r.Country.ISOCode = "US"
	if r.HasCity() {
		t.Fatal("country alone should not prevent a city fallback")
	}
	r.City.GeonameID = 1
	if !r.HasCity() {
		t.Fatal("a city ID alone should protect the existing city")
	}
	r.City.GeonameID = 0
	r.City.Names = map[string]string{"zh-CN": "南京"}
	if !r.HasCity() {
		t.Fatal("non-English city names should protect the existing city")
	}
}
