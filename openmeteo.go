package vreme

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

var (
	openMeteoForecastURL = "https://api.open-meteo.com/v1/forecast"
	openMeteoAirURL      = "https://air-quality-api.open-meteo.com/v1/air-quality"
	openMeteoSearchURL   = "https://geocoding-api.open-meteo.com/v1/search"
)

const (
	openMeteoCurrent = "temperature_2m,relative_humidity_2m,apparent_temperature,is_day,precipitation,weather_code," +
		"cloud_cover,pressure_msl,wind_speed_10m,wind_direction_10m,wind_gusts_10m,visibility,uv_index,dew_point_2m"
	openMeteoHourly = "temperature_2m,apparent_temperature,precipitation_probability,precipitation,weather_code," +
		"wind_speed_10m,wind_direction_10m,is_day"
	openMeteoDaily = "weather_code,temperature_2m_max,temperature_2m_min,sunrise,sunset,precipitation_sum," +
		"precipitation_probability_max,wind_speed_10m_max,wind_direction_10m_dominant,uv_index_max"
)

type openMeteo struct {
	client *http.Client
	lang   string
}

func (p *openMeteo) Name() string { return "Open-Meteo" }

type openMeteoResponse struct {
	Offset  int `json:"utc_offset_seconds"`
	Current struct {
		Time       string  `json:"time"`
		Temp       float64 `json:"temperature_2m"`
		Humidity   float64 `json:"relative_humidity_2m"`
		FeelsLike  float64 `json:"apparent_temperature"`
		IsDay      int     `json:"is_day"`
		Precip     float64 `json:"precipitation"`
		Code       int     `json:"weather_code"`
		Clouds     float64 `json:"cloud_cover"`
		Pressure   float64 `json:"pressure_msl"`
		WindSpeed  float64 `json:"wind_speed_10m"`
		WindDir    float64 `json:"wind_direction_10m"`
		WindGust   float64 `json:"wind_gusts_10m"`
		Visibility float64 `json:"visibility"`
		UV         float64 `json:"uv_index"`
		DewPoint   float64 `json:"dew_point_2m"`
	} `json:"current"`
	Hourly struct {
		Time       []string  `json:"time"`
		Temp       []float64 `json:"temperature_2m"`
		FeelsLike  []float64 `json:"apparent_temperature"`
		PrecipProb []float64 `json:"precipitation_probability"`
		Precip     []float64 `json:"precipitation"`
		Code       []int     `json:"weather_code"`
		WindSpeed  []float64 `json:"wind_speed_10m"`
		WindDir    []float64 `json:"wind_direction_10m"`
		IsDay      []int     `json:"is_day"`
	} `json:"hourly"`
	Daily struct {
		Time       []string  `json:"time"`
		Code       []int     `json:"weather_code"`
		TempMax    []float64 `json:"temperature_2m_max"`
		TempMin    []float64 `json:"temperature_2m_min"`
		Sunrise    []string  `json:"sunrise"`
		Sunset     []string  `json:"sunset"`
		Precip     []float64 `json:"precipitation_sum"`
		PrecipProb []float64 `json:"precipitation_probability_max"`
		WindSpeed  []float64 `json:"wind_speed_10m_max"`
		WindDir    []float64 `json:"wind_direction_10m_dominant"`
		UV         []float64 `json:"uv_index_max"`
	} `json:"daily"`
}

type openMeteoAirResponse struct {
	Current struct {
		Index *float64 `json:"european_aqi"`
		PM10  float64  `json:"pm10"`
		PM25  float64  `json:"pm2_5"`
	} `json:"current"`
}

type openMeteoSearchResponse struct {
	Results []struct {
		Name        string  `json:"name"`
		Lat         float64 `json:"latitude"`
		Lon         float64 `json:"longitude"`
		CountryCode string  `json:"country_code"`
		Admin1      string  `json:"admin1"`
	} `json:"results"`
}

func coords(loc Location) url.Values {
	v := url.Values{}
	v.Set("latitude", strconv.FormatFloat(loc.Lat, 'f', 4, 64))
	v.Set("longitude", strconv.FormatFloat(loc.Lon, 'f', 4, 64))
	v.Set("timezone", "auto")
	return v
}

func (p *openMeteo) Forecast(ctx context.Context, loc Location) (*Forecast, error) {
	v := coords(loc)
	v.Set("current", openMeteoCurrent)
	v.Set("hourly", openMeteoHourly)
	v.Set("daily", openMeteoDaily)
	v.Set("forecast_days", "8")
	v.Set("wind_speed_unit", "ms")
	body, err := get(ctx, p.client, openMeteoForecastURL+"?"+v.Encode())
	if err != nil {
		return nil, err
	}
	f, err := parseOpenMeteo(body)
	if err != nil {
		return nil, err
	}
	f.Location = loc

	v = coords(loc)
	v.Set("current", "european_aqi,pm10,pm2_5")
	if body, err := get(ctx, p.client, openMeteoAirURL+"?"+v.Encode()); err == nil {
		f.Air = parseOpenMeteoAir(body)
	}
	return f, nil
}

func parseOpenMeteo(body []byte) (*Forecast, error) {
	var r openMeteoResponse
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("vreme: Open-Meteo: %w", err)
	}
	zone := time.FixedZone("", r.Offset)
	parse := func(s string) time.Time {
		for _, layout := range []string{"2006-01-02T15:04", "2006-01-02"} {
			if t, err := time.ParseInLocation(layout, s, zone); err == nil {
				return t
			}
		}
		return time.Time{}
	}

	c := r.Current
	f := &Forecast{
		Provider: OpenMeteo,
		Fetched:  time.Now(),
		Offset:   r.Offset,
		Current: Current{
			Time:        parse(c.Time),
			Condition:   wmoCondition(c.Code),
			Description: wmoDescription(c.Code),
			Day:         c.IsDay == 1,
			Temp:        c.Temp,
			FeelsLike:   c.FeelsLike,
			DewPoint:    c.DewPoint,
			Humidity:    c.Humidity,
			Pressure:    c.Pressure,
			Clouds:      c.Clouds,
			Visibility:  c.Visibility,
			Precip:      c.Precip,
			WindSpeed:   c.WindSpeed,
			WindGust:    c.WindGust,
			WindDir:     c.WindDir,
			UV:          c.UV,
			HasUV:       true,
		},
	}

	h := r.Hourly
	for i, ts := range h.Time {
		f.Hourly = append(f.Hourly, Hour{
			Time:       parse(ts),
			Condition:  wmoCondition(at(h.Code, i)),
			Day:        at(h.IsDay, i) == 1,
			Temp:       at(h.Temp, i),
			FeelsLike:  at(h.FeelsLike, i),
			PrecipProb: at(h.PrecipProb, i),
			Precip:     at(h.Precip, i),
			WindSpeed:  at(h.WindSpeed, i),
			WindDir:    at(h.WindDir, i),
		})
	}

	d := r.Daily
	for i, ts := range d.Time {
		f.Daily = append(f.Daily, Day{
			Date:       parse(ts),
			Condition:  wmoCondition(at(d.Code, i)),
			TempMin:    at(d.TempMin, i),
			TempMax:    at(d.TempMax, i),
			PrecipProb: at(d.PrecipProb, i),
			Precip:     at(d.Precip, i),
			WindSpeed:  at(d.WindSpeed, i),
			WindDir:    at(d.WindDir, i),
			Sunrise:    parse(at(d.Sunrise, i)),
			Sunset:     parse(at(d.Sunset, i)),
			UV:         at(d.UV, i),
			HasUV:      true,
		})
	}
	return f, nil
}

func parseOpenMeteoAir(body []byte) *AirQuality {
	var r openMeteoAirResponse
	if json.Unmarshal(body, &r) != nil || r.Current.Index == nil {
		return nil
	}
	idx := *r.Current.Index
	return &AirQuality{Level: europeanAQILevel(idx), Index: idx, PM25: r.Current.PM25, PM10: r.Current.PM10}
}

func (p *openMeteo) Search(ctx context.Context, query string) ([]Location, error) {
	v := url.Values{}
	v.Set("name", query)
	v.Set("count", "10")
	v.Set("language", cmp.Or(p.lang, "en"))
	body, err := get(ctx, p.client, openMeteoSearchURL+"?"+v.Encode())
	if err != nil {
		return nil, err
	}
	return parseOpenMeteoSearch(body)
}

func parseOpenMeteoSearch(body []byte) ([]Location, error) {
	var r openMeteoSearchResponse
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("vreme: Open-Meteo: %w", err)
	}
	locs := make([]Location, 0, len(r.Results))
	for _, res := range r.Results {
		locs = append(locs, Location{Name: res.Name, Region: res.Admin1, Country: res.CountryCode, Lat: res.Lat, Lon: res.Lon})
	}
	return locs, nil
}

// at returns s[i], or the zero value when the service sent a shorter series.
func at[T any](s []T, i int) T {
	if i < len(s) {
		return s[i]
	}
	var zero T
	return zero
}

func wmoCondition(code int) Condition {
	switch code {
	case 0:
		return Clear
	case 1:
		return PartlyCloudy
	case 2:
		return Cloudy
	case 3:
		return Overcast
	case 45, 48:
		return Fog
	case 51, 53, 55:
		return Drizzle
	case 56, 57, 66, 67:
		return FreezingRain
	case 61, 63:
		return Rain
	case 65, 82:
		return HeavyRain
	case 71, 73, 77:
		return Snow
	case 75:
		return HeavySnow
	case 80, 81:
		return Showers
	case 85, 86:
		return SnowShowers
	case 95, 96, 99:
		return Thunderstorm
	}
	return Cloudy
}

var wmoDescriptions = map[int]string{
	0:  "clear sky",
	1:  "mainly clear",
	2:  "partly cloudy",
	3:  "overcast",
	45: "fog",
	48: "depositing rime fog",
	51: "light drizzle",
	53: "drizzle",
	55: "dense drizzle",
	56: "light freezing drizzle",
	57: "freezing drizzle",
	61: "light rain",
	63: "rain",
	65: "heavy rain",
	66: "light freezing rain",
	67: "freezing rain",
	71: "light snow",
	73: "snow",
	75: "heavy snow",
	77: "snow grains",
	80: "light rain showers",
	81: "rain showers",
	82: "violent rain showers",
	85: "snow showers",
	86: "heavy snow showers",
	95: "thunderstorm",
	96: "thunderstorm with hail",
	99: "thunderstorm with heavy hail",
}

func wmoDescription(code int) string {
	if s, ok := wmoDescriptions[code]; ok {
		return s
	}
	return "unknown"
}
