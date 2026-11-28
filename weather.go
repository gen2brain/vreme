// Package vreme fetches current conditions and forecasts from Open-Meteo or OpenWeatherMap
// into one model. Values are SI: degrees Celsius, metres per second, hectopascals, millimetres and metres.
package vreme

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Version is the library version.
const Version = "0.1.0"

// Condition is the kind of weather an icon and a background are chosen for.
type Condition int

// Conditions, from fair to severe.
const (
	Clear Condition = iota
	PartlyCloudy
	Cloudy
	Overcast
	Fog
	Drizzle
	Rain
	HeavyRain
	FreezingRain
	Sleet
	Snow
	HeavySnow
	Showers
	SnowShowers
	Thunderstorm
)

var conditionNames = [...]string{
	Clear:        "clear",
	PartlyCloudy: "partly-cloudy",
	Cloudy:       "cloudy",
	Overcast:     "overcast",
	Fog:          "fog",
	Drizzle:      "drizzle",
	Rain:         "rain",
	HeavyRain:    "heavy-rain",
	FreezingRain: "freezing-rain",
	Sleet:        "sleet",
	Snow:         "snow",
	HeavySnow:    "heavy-snow",
	Showers:      "showers",
	SnowShowers:  "snow-showers",
	Thunderstorm: "thunderstorm",
}

// String returns the condition name.
func (c Condition) String() string {
	if c < 0 || int(c) >= len(conditionNames) {
		return "unknown"
	}
	return conditionNames[c]
}

// Wet reports whether the condition falls as rain or snow.
func (c Condition) Wet() bool {
	return c >= Drizzle && c != Fog
}

// Location is a place a forecast is fetched for.
type Location struct {
	Name    string  `json:"name"`
	Region  string  `json:"region,omitempty"`
	Country string  `json:"country,omitempty"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
}

// String returns the name with the country code.
func (l Location) String() string {
	if l.Country == "" {
		return l.Name
	}
	return l.Name + ", " + l.Country
}

// Current is the weather right now.
type Current struct {
	Time        time.Time `json:"time"`
	Condition   Condition `json:"condition"`
	Description string    `json:"description"`
	Day         bool      `json:"day"`
	Temp        float64   `json:"temp"`
	FeelsLike   float64   `json:"feels_like"`
	DewPoint    float64   `json:"dew_point"`
	Humidity    float64   `json:"humidity"`
	Pressure    float64   `json:"pressure"`
	Clouds      float64   `json:"clouds"`
	Visibility  float64   `json:"visibility"`
	Precip      float64   `json:"precip"`
	WindSpeed   float64   `json:"wind_speed"`
	WindGust    float64   `json:"wind_gust"`
	WindDir     float64   `json:"wind_dir"`
	UV          float64   `json:"uv"`
	HasUV       bool      `json:"has_uv"`
}

// Hour is one step of the hourly forecast.
type Hour struct {
	Time       time.Time `json:"time"`
	Condition  Condition `json:"condition"`
	Day        bool      `json:"day"`
	Temp       float64   `json:"temp"`
	FeelsLike  float64   `json:"feels_like"`
	PrecipProb float64   `json:"precip_prob"`
	Precip     float64   `json:"precip"`
	WindSpeed  float64   `json:"wind_speed"`
	WindDir    float64   `json:"wind_dir"`
}

// Day is one day of the daily forecast.
type Day struct {
	Date       time.Time `json:"date"`
	Condition  Condition `json:"condition"`
	TempMin    float64   `json:"temp_min"`
	TempMax    float64   `json:"temp_max"`
	PrecipProb float64   `json:"precip_prob"`
	Precip     float64   `json:"precip"`
	WindSpeed  float64   `json:"wind_speed"`
	WindDir    float64   `json:"wind_dir"`
	Sunrise    time.Time `json:"sunrise,omitzero"`
	Sunset     time.Time `json:"sunset,omitzero"`
	UV         float64   `json:"uv"`
	HasUV      bool      `json:"has_uv"`
}

// AirQuality is the air quality band with the particulate matter in µg/m³.
type AirQuality struct {
	Level int     `json:"level"`
	Index float64 `json:"index,omitzero"`
	PM25  float64 `json:"pm2_5"`
	PM10  float64 `json:"pm10"`
}

var airLevels = [...]string{"Good", "Fair", "Moderate", "Poor", "Very poor", "Extremely poor"}

// Label returns the name of the band.
func (a AirQuality) Label() string {
	return airLevels[min(max(a.Level, 0), len(airLevels)-1)]
}

// europeanAQILevel returns the band of a European AQI value, 0 (good) to 5 (extremely poor).
func europeanAQILevel(index float64) int {
	for i, limit := range []float64{20, 40, 60, 80, 100} {
		if index <= limit {
			return i
		}
	}
	return 5
}

// Forecast is everything shown for one location.
type Forecast struct {
	Location Location    `json:"location"`
	Provider string      `json:"provider"`
	Fetched  time.Time   `json:"fetched"`
	Offset   int         `json:"offset"`
	Current  Current     `json:"current"`
	Hourly   []Hour      `json:"hourly"`
	Daily    []Day       `json:"daily"`
	Air      *AirQuality `json:"air,omitempty"`
}

// Zone returns the location's time zone as a fixed offset.
func (f *Forecast) Zone() *time.Location {
	return time.FixedZone("", f.Offset)
}

// Upcoming returns at most n forecast steps from the one now falls in.
func (f *Forecast) Upcoming(now time.Time, n int) []Hour {
	step := time.Hour
	if len(f.Hourly) > 1 {
		step = f.Hourly[1].Time.Sub(f.Hourly[0].Time)
	}
	for i, h := range f.Hourly {
		if h.Time.Add(step).After(now) {
			return f.Hourly[i:min(len(f.Hourly), i+n)]
		}
	}
	return nil
}

// Today returns the daily entry now falls in.
func (f *Forecast) Today(now time.Time) (Day, bool) {
	t := now.In(f.Zone())
	for _, d := range f.Daily {
		dd := d.Date.In(f.Zone())
		if dd.Year() == t.Year() && dd.YearDay() == t.YearDay() {
			return d, true
		}
	}
	return Day{}, false
}

// Provider is a weather service.
type Provider interface {
	// Name returns the service name shown to the user.
	Name() string
	// Forecast fetches the weather for loc.
	Forecast(ctx context.Context, loc Location) (*Forecast, error)
	// Search finds places by name.
	Search(ctx context.Context, query string) ([]Location, error)
}

// Providers are the provider identifiers accepted by NewProvider.
const (
	OpenMeteo      = "open-meteo"
	OpenWeatherMap = "openweathermap"
)

// ErrNoKey is returned when OpenWeatherMap is chosen without an API key.
var ErrNoKey = errors.New("vreme: OpenWeatherMap needs an API key")

// NewProvider returns the provider with the given identifier.
func NewProvider(id, key, lang string, client *http.Client) (Provider, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	switch id {
	case OpenMeteo, "":
		return &openMeteo{client: client, lang: lang}, nil
	case OpenWeatherMap:
		if key == "" {
			return nil, ErrNoKey
		}
		return &openWeatherMap{client: client, key: key, lang: lang}, nil
	}
	return nil, fmt.Errorf("vreme: unknown provider %q", id)
}

// get fetches url and returns the body of a successful response.
func get(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "vreme/"+Version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{Code: resp.StatusCode, Message: errorMessage(body)}
	}
	return body, nil
}

// StatusError is a response other than 200 OK.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("HTTP %d %s", e.Code, http.StatusText(e.Code))
	}
	return fmt.Sprintf("HTTP %d: %s", e.Code, e.Message)
}

// errorMessage returns the reason a service gives in an error body.
func errorMessage(body []byte) string {
	var r struct {
		Reason  string `json:"reason"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &r) == nil {
		return cmp.Or(r.Reason, r.Message)
	}
	return ""
}
