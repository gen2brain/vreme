package vreme

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Imported holds the settings taken over from an earlier weather app.
type Imported struct {
	Key    string
	Cities []Location
	System string
	Wind   string
}

// ImportPath returns the path of the configuration ReadImport reads.
func ImportPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "meteo-qt", "meteo-qt.conf")
}

// ReadImport reads the API key, the cities and the units from an imported configuration.
// The cities carry a name and a country only; they are found with a Provider's Search.
func ReadImport(r io.Reader) (*Imported, error) {
	m := &Imported{System: Metric, Wind: MetresPerSecond}
	general := false
	var city, country string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			general = line == "[General]"
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !general || !ok {
			continue
		}
		value = strings.Trim(value, `"`)
		switch key {
		case "APPID":
			m.Key = value
		case "City":
			city = value
		case "Country":
			country = value
		case "Unit":
			if value == Imperial {
				m.System = Imperial
			}
		case "Wind_unit":
			if value == "bf" {
				m.Wind = Beaufort
			}
		case "CityList":
			for item := range strings.SplitSeq(strings.Trim(value, "[]"), ",") {
				item = strings.Trim(strings.TrimSpace(item), `'`)
				parts := strings.Split(item, "_")
				if len(parts) > 2 {
					parts = parts[:len(parts)-1]
				}
				if len(parts) < 2 {
					continue
				}
				n := len(parts) - 1
				m.Cities = append(m.Cities, Location{Name: strings.Join(parts[:n], "_"), Country: parts[n]})
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(m.Cities) == 0 && city != "" {
		m.Cities = []Location{{Name: city, Country: country}}
	}
	if city != "" {
		for i, c := range m.Cities {
			if c.Name == city && c.Country == country {
				m.Cities[0], m.Cities[i] = m.Cities[i], m.Cities[0]
				break
			}
		}
	}
	return m, nil
}
