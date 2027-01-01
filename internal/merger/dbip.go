package merger

import (
	"strings"

	"github.com/maxmind/mmdbwriter/mmdbtype"
)

// DB-IP often omits the time zone. Only reuse a GeoLite2 city's zone
// when the country, first subdivision and city match and the zone is unique.
type cityKey struct {
	country, state, city string
}

func (m *Merger) indexCityZone(record *MergedRecord) {
	if len(record.Subdivisions) == 0 || record.Location.TimeZone == "" {
		return
	}
	key := cityKey{record.Country.ISOCode, record.Subdivisions[0].Names["en"], record.City.Names["en"]}
	if key.country == "" || key.state == "" || key.city == "" {
		return
	}
	zone := record.Location.TimeZone
	if prev, ok := m.cityZones[key]; ok && prev != zone {
		zone = "" // Conflicting observations stay ambiguous.
	}
	m.cityZones[key] = zone
}

func placeName(place mmdbtype.Map, lang string) string {
	names, _ := place[keyNames].(mmdbtype.Map)
	name, _ := names[mmdbtype.String(lang)].(mmdbtype.String)
	return string(name)
}

// mergeDBIP checks each existing leaf separately. A single DB-IP network can
// span multiple GeoLite2 countries or subdivisions.
func mergeDBIP(existing, dbip mmdbtype.Map) (mmdbtype.Map, bool) {
	if existing[keyCity] != nil {
		return existing, false
	}
	if country, ok := existing[keyCountry].(mmdbtype.Map); ok {
		other, _ := dbip[keyCountry].(mmdbtype.Map)
		iso, _ := country[keyISOCode].(mmdbtype.String)
		if iso == "" || other[keyISOCode] != iso || dbip[keyCity] == nil {
			return existing, false
		}
	}
	if sub := firstSubdivision(existing); sub != nil && dbip[keyCity] != nil {
		name := placeName(sub, "en")
		if name == "" || !strings.EqualFold(name, placeName(firstSubdivision(dbip), "en")) {
			return existing, false
		}
	}

	// Use city coordinates together instead of leaving a country centroid,
	// its accuracy radius or metro code attached to the new city.
	loc, _ := dbip[keyLocation].(mmdbtype.Map)
	if dbip[keyCity] == nil || loc[keyLatitude] == nil || loc[keyLongitude] == nil {
		return mergeMMDBMapsChanged(existing, dbip)
	}
	out := shallowCopyMMDBMap(existing, len(dbip))
	for k, v := range dbip {
		if out[k] == nil {
			out[k] = v
		}
	}
	prev, _ := existing[keyLocation].(mmdbtype.Map)
	if loc[keyTimeZone] == nil && prev[keyTimeZone] != nil {
		loc = shallowCopyMMDBMap(loc, 1)
		loc[keyTimeZone] = prev[keyTimeZone]
	}
	out[keyLocation] = loc
	return out, true
}
