package vreme

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var belgrade = Location{Name: "Belgrade", Country: "RS", Lat: 44.804, Lon: 20.4651}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseOpenMeteo(t *testing.T) {
	f, err := parseOpenMeteo(readTestdata(t, "openmeteo_forecast.json"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Offset != 3600 {
		t.Errorf("offset = %d", f.Offset)
	}
	c := f.Current
	if c.Temp != 3.3 || c.Humidity != 94 || c.Condition != Drizzle || !c.Day || c.Description != "light drizzle" {
		t.Errorf("current = %+v", c)
	}
	if got := c.Time.Format(time.RFC3339); got != "2026-11-28T07:30:00+01:00" {
		t.Errorf("current time = %s", got)
	}
	if len(f.Hourly) != 8*24 || len(f.Daily) != 8 {
		t.Fatalf("hourly %d, daily %d", len(f.Hourly), len(f.Daily))
	}
	d := f.Daily[1]
	if d.TempMin != -1.8 || d.TempMax != 3.4 || d.Sunrise.Format("15:04") != "06:53" || d.Sunset.Format("15:04") != "15:59" {
		t.Errorf("day 1 = %+v", d)
	}
	up := f.Upcoming(c.Time, 24)
	if len(up) != 24 || up[0].Time.Hour() != 7 {
		t.Errorf("upcoming starts at %v, %d hours", up[0].Time, len(up))
	}
	if today, ok := f.Today(c.Time); !ok || !today.Date.Equal(f.Daily[0].Date) {
		t.Errorf("today = %v %v", today.Date, ok)
	}
}

func TestParseOpenMeteoAir(t *testing.T) {
	a := parseOpenMeteoAir(readTestdata(t, "openmeteo_air.json"))
	if a == nil || a.Index != 40 || a.Level != 1 || a.Label() != "Fair" || a.PM25 != 15.5 {
		t.Errorf("air = %+v", a)
	}
}

func TestParseOpenMeteoSearch(t *testing.T) {
	locs, err := parseOpenMeteoSearch(readTestdata(t, "openmeteo_search.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(locs) == 0 || locs[0].Name != "Veliko Gradište" || locs[0].Country != "RS" || locs[0].Region != "Central Serbia" {
		t.Errorf("search = %+v", locs)
	}
}

func TestParseOpenWeatherMap(t *testing.T) {
	f, err := parseOpenWeatherMap(readTestdata(t, "owm_weather.json"), readTestdata(t, "owm_forecast.json"), belgrade)
	if err != nil {
		t.Fatal(err)
	}
	c := f.Current
	if c.Temp != 2.98 || c.Condition != HeavyRain || c.Description != "heavy intensity rain" || !c.Day || c.Precip != 4.1 {
		t.Errorf("current = %+v", c)
	}
	if len(f.Hourly) != 40 {
		t.Errorf("hourly = %d", len(f.Hourly))
	}
	if len(f.Daily) < 5 || len(f.Daily) > 6 {
		t.Fatalf("daily = %d", len(f.Daily))
	}
	for i, d := range f.Daily {
		if d.TempMin > d.TempMax || d.Sunrise.IsZero() || !d.Sunrise.Before(d.Sunset) {
			t.Errorf("day %d = %+v", i, d)
		}
		if i > 0 && d.Date.Sub(f.Daily[i-1].Date) != 24*time.Hour {
			t.Errorf("day %d date %v", i, d.Date)
		}
	}
	if up := f.Upcoming(c.Time, 9); len(up) != 9 || !up[0].Time.Equal(f.Hourly[0].Time) {
		t.Errorf("upcoming starts at %v", up[0].Time)
	}
	if f.Daily[0].Sunrise.Format("15:04") != "06:51" {
		t.Errorf("sunrise = %v", f.Daily[0].Sunrise)
	}
}

func TestParseOpenWeatherMapAir(t *testing.T) {
	a := parseOpenWeatherMapAir(readTestdata(t, "owm_air.json"))
	if a == nil || a.Level != 0 || a.PM10 != 7.9 {
		t.Errorf("air = %+v", a)
	}
}

func TestParseOpenWeatherMapSearch(t *testing.T) {
	locs, err := parseOpenWeatherMapSearch(readTestdata(t, "owm_search.json"), "sr")
	if err != nil {
		t.Fatal(err)
	}
	if len(locs) != 1 || locs[0].Name != "Костолац" || locs[0].Country != "RS" {
		t.Errorf("search = %+v", locs)
	}
}

func TestProviders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		files := map[string]string{
			"/v1/forecast":            "openmeteo_forecast.json",
			"/v1/air-quality":         "openmeteo_air.json",
			"/v1/search":              "openmeteo_search.json",
			"/data/2.5/weather":       "owm_weather.json",
			"/data/2.5/forecast":      "owm_forecast.json",
			"/data/2.5/air_pollution": "owm_air.json",
			"/geo/1.0/direct":         "owm_search.json",
		}
		name, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(readTestdata(t, name))
	}))
	defer srv.Close()

	openMeteoForecastURL = srv.URL + "/v1/forecast"
	openMeteoAirURL = srv.URL + "/v1/air-quality"
	openMeteoSearchURL = srv.URL + "/v1/search"
	openWeatherMapURL = srv.URL

	for _, id := range []string{OpenMeteo, OpenWeatherMap} {
		p, err := NewProvider(id, "key", "", srv.Client())
		if err != nil {
			t.Fatal(err)
		}
		f, err := p.Forecast(t.Context(), belgrade)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if f.Air == nil || f.Location != belgrade || f.Provider != id {
			t.Errorf("%s: forecast = %+v", id, f)
		}
		locs, err := p.Search(t.Context(), "x")
		if err != nil || len(locs) == 0 {
			t.Errorf("%s: search = %v, %v", id, locs, err)
		}
	}

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"reason":"The service is overloaded","error":true}`))
	}))
	defer failing.Close()
	openMeteoForecastURL = failing.URL
	p, _ := NewProvider(OpenMeteo, "", "", failing.Client())
	_, err := p.Forecast(t.Context(), belgrade)
	if se, ok := errors.AsType[*StatusError](err); !ok || se.Code != 503 || err.Error() != "HTTP 503: The service is overloaded" {
		t.Errorf("error = %v", err)
	}

	if _, err := NewProvider(OpenWeatherMap, "", "", nil); !errors.Is(err, ErrNoKey) {
		t.Errorf("no key: %v", err)
	}
}

func TestUnits(t *testing.T) {
	m := Units{System: Metric, Wind: MetresPerSecond}
	i := Units{System: Imperial, Wind: MilesHour}
	tests := []struct{ got, want string }{
		{m.Temp(-0.4), "0°"},
		{m.Temp(-2.6), "-3°"},
		{i.Temp(20), "68°"},
		{m.WindSpeed(3.64), "3.6 m/s"},
		{i.WindSpeed(10), "22 mph"},
		{Units{Wind: KilometresHour}.WindSpeed(10), "36 km/h"},
		{Units{Wind: Knots}.WindSpeed(10), "19 kn"},
		{Units{Wind: Beaufort}.WindSpeed(6), "4 Bft"},
		{m.Pressure(1025.1), "1025 hPa"},
		{i.Pressure(1013.25), "29.92 inHg"},
		{m.Distance(4080), "4.1 km"},
		{m.Distance(800), "800 m"},
		{m.Precip(7.6), "7.6 mm"},
		{Compass(327), "NNW"},
		{Compass(359), "N"},
		{Compass(-90), "W"},
		{BeaufortName(BeaufortScale(30)), "violent storm"},
		{UVLevel(7.69), "High"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
	if d := dewPoint(3.3, 94); d < 2.3 || d > 2.5 {
		t.Errorf("dew point = %v", d)
	}
}

func TestSunTimes(t *testing.T) {
	zone := time.FixedZone("", 3600)
	near := func(got time.Time, hour, minute int) bool {
		want := time.Date(2026, 11, 29, hour, minute, 0, 0, zone)
		return absDuration(got.Sub(want)) <= 2*time.Minute
	}
	rise, set := SunTimes(time.Date(2026, 11, 29, 0, 0, 0, 0, zone), belgrade.Lat, belgrade.Lon)
	if !near(rise, 6, 53) || !near(set, 15, 59) {
		t.Errorf("sun = %v %v", rise, set)
	}
	rise, _ = SunTimes(time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC), 78, 15)
	if !rise.IsZero() {
		t.Errorf("polar day sunrise = %v", rise)
	}
}

func TestReadImport(t *testing.T) {
	conf := `[General]
APPID=abc
City=Kostolac
CityList="['Belgrade_RS_792680', 'Kostolac_RS_785756', 'Veliko Gradište_RS_784535']"
Country=RS
Unit=metric
Wind_unit=bf

[MainWindow]
City=ignored
`
	m, err := ReadImport(strings.NewReader(conf))
	if err != nil {
		t.Fatal(err)
	}
	if m.Key != "abc" || m.System != Metric || m.Wind != Beaufort || len(m.Cities) != 3 {
		t.Fatalf("imported = %+v", m)
	}
	if m.Cities[0].Name != "Kostolac" || m.Cities[2].Name != "Veliko Gradište" || m.Cities[2].Country != "RS" {
		t.Errorf("cities = %+v", m.Cities)
	}
}

func TestCache(t *testing.T) {
	f, err := parseOpenMeteo(readTestdata(t, "openmeteo_forecast.json"))
	if err != nil {
		t.Fatal(err)
	}
	f.Location = belgrade
	c := Cache{Dir: t.TempDir()}
	if c.Load(OpenMeteo, belgrade) != nil {
		t.Fatal("empty cache returned a forecast")
	}
	if err := c.Save(f); err != nil {
		t.Fatal(err)
	}
	g := c.Load(OpenMeteo, belgrade)
	if g == nil || g.Current.Temp != f.Current.Temp || len(g.Hourly) != len(f.Hourly) || !g.Current.Time.Equal(f.Current.Time) {
		t.Errorf("cached = %+v", g)
	}
}
