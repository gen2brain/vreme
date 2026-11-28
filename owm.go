package vreme

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var openWeatherMapURL = "https://api.openweathermap.org"

type openWeatherMap struct {
	client *http.Client
	key    string
	lang   string
}

func (p *openWeatherMap) Name() string { return "OpenWeatherMap" }

type owmWeather struct {
	ID          int    `json:"id"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

type owmPrecip struct {
	OneHour   float64 `json:"1h"`
	ThreeHour float64 `json:"3h"`
}

type owmCurrent struct {
	Dt      int64        `json:"dt"`
	Weather []owmWeather `json:"weather"`
	Main    struct {
		Temp      float64 `json:"temp"`
		FeelsLike float64 `json:"feels_like"`
		Pressure  float64 `json:"pressure"`
		Humidity  float64 `json:"humidity"`
	} `json:"main"`
	Visibility float64 `json:"visibility"`
	Wind       struct {
		Speed float64 `json:"speed"`
		Deg   float64 `json:"deg"`
		Gust  float64 `json:"gust"`
	} `json:"wind"`
	Clouds struct {
		All float64 `json:"all"`
	} `json:"clouds"`
	Rain     owmPrecip `json:"rain"`
	Snow     owmPrecip `json:"snow"`
	Timezone int       `json:"timezone"`
	Sys      struct {
		Sunrise int64 `json:"sunrise"`
		Sunset  int64 `json:"sunset"`
	} `json:"sys"`
}

type owmForecast struct {
	List []struct {
		Dt      int64        `json:"dt"`
		Weather []owmWeather `json:"weather"`
		Main    struct {
			Temp      float64 `json:"temp"`
			FeelsLike float64 `json:"feels_like"`
		} `json:"main"`
		Wind struct {
			Speed float64 `json:"speed"`
			Deg   float64 `json:"deg"`
		} `json:"wind"`
		Pop  float64   `json:"pop"`
		Rain owmPrecip `json:"rain"`
		Snow owmPrecip `json:"snow"`
		Sys  struct {
			Pod string `json:"pod"`
		} `json:"sys"`
	} `json:"list"`
	City struct {
		Timezone int `json:"timezone"`
	} `json:"city"`
}

type owmAir struct {
	List []struct {
		Main struct {
			AQI int `json:"aqi"`
		} `json:"main"`
		Components struct {
			PM25 float64 `json:"pm2_5"`
			PM10 float64 `json:"pm10"`
		} `json:"components"`
	} `json:"list"`
}

type owmPlace struct {
	Name       string            `json:"name"`
	LocalNames map[string]string `json:"local_names"`
	Lat        float64           `json:"lat"`
	Lon        float64           `json:"lon"`
	Country    string            `json:"country"`
	State      string            `json:"state"`
}

func (p *openWeatherMap) query(loc Location) url.Values {
	v := url.Values{}
	v.Set("lat", strconv.FormatFloat(loc.Lat, 'f', 4, 64))
	v.Set("lon", strconv.FormatFloat(loc.Lon, 'f', 4, 64))
	v.Set("units", "metric")
	v.Set("lang", cmp.Or(p.lang, "en"))
	v.Set("appid", p.key)
	return v
}

func (p *openWeatherMap) Forecast(ctx context.Context, loc Location) (*Forecast, error) {
	v := p.query(loc).Encode()
	current, err := get(ctx, p.client, openWeatherMapURL+"/data/2.5/weather?"+v)
	if err != nil {
		return nil, err
	}
	forecast, err := get(ctx, p.client, openWeatherMapURL+"/data/2.5/forecast?"+v)
	if err != nil {
		return nil, err
	}
	f, err := parseOpenWeatherMap(current, forecast, loc)
	if err != nil {
		return nil, err
	}
	if body, err := get(ctx, p.client, openWeatherMapURL+"/data/2.5/air_pollution?"+v); err == nil {
		f.Air = parseOpenWeatherMapAir(body)
	}
	return f, nil
}

func parseOpenWeatherMap(current, forecast []byte, loc Location) (*Forecast, error) {
	var c owmCurrent
	if err := json.Unmarshal(current, &c); err != nil {
		return nil, fmt.Errorf("vreme: OpenWeatherMap: %w", err)
	}
	var fc owmForecast
	if err := json.Unmarshal(forecast, &fc); err != nil {
		return nil, fmt.Errorf("vreme: OpenWeatherMap: %w", err)
	}
	zone := time.FixedZone("", c.Timezone)
	w := first(c.Weather)
	f := &Forecast{
		Location: loc,
		Provider: OpenWeatherMap,
		Fetched:  time.Now(),
		Offset:   c.Timezone,
		Current: Current{
			Time:        time.Unix(c.Dt, 0).In(zone),
			Condition:   owmCondition(w.ID),
			Description: w.Description,
			Day:         !strings.HasSuffix(w.Icon, "n"),
			Temp:        c.Main.Temp,
			FeelsLike:   c.Main.FeelsLike,
			DewPoint:    dewPoint(c.Main.Temp, c.Main.Humidity),
			Humidity:    c.Main.Humidity,
			Pressure:    c.Main.Pressure,
			Clouds:      c.Clouds.All,
			Visibility:  c.Visibility,
			Precip:      c.Rain.OneHour + c.Snow.OneHour,
			WindSpeed:   c.Wind.Speed,
			WindGust:    c.Wind.Gust,
			WindDir:     c.Wind.Deg,
		},
	}

	for _, e := range fc.List {
		ew := first(e.Weather)
		f.Hourly = append(f.Hourly, Hour{
			Time:       time.Unix(e.Dt, 0).In(zone),
			Condition:  owmCondition(ew.ID),
			Day:        e.Sys.Pod != "n",
			Temp:       e.Main.Temp,
			FeelsLike:  e.Main.FeelsLike,
			PrecipProb: e.Pop * 100,
			Precip:     e.Rain.ThreeHour + e.Snow.ThreeHour,
			WindSpeed:  e.Wind.Speed,
			WindDir:    e.Wind.Deg,
		})
	}
	f.Daily = dailyFromHours(f.Current, f.Hourly, zone, loc)
	if len(f.Daily) > 0 && c.Sys.Sunrise != 0 {
		f.Daily[0].Sunrise = time.Unix(c.Sys.Sunrise, 0).In(zone)
		f.Daily[0].Sunset = time.Unix(c.Sys.Sunset, 0).In(zone)
	}
	return f, nil
}

// dailyFromHours groups the 3-hour steps into local days, starting with today.
// A day takes the condition of the step nearest 13:00; a trailing day the steps cover only partly is dropped.
func dailyFromHours(cur Current, hours []Hour, zone *time.Location, loc Location) []Day {
	var days []Day
	var fromNoon []time.Duration
	add := func(t time.Time, temp float64, cond Condition) {
		date := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, zone)
		off := absDuration(t.Sub(date.Add(13 * time.Hour)))
		if n := len(days); n > 0 && days[n-1].Date.Equal(date) {
			d := &days[n-1]
			d.TempMin = min(d.TempMin, temp)
			d.TempMax = max(d.TempMax, temp)
			if off < fromNoon[n-1] {
				fromNoon[n-1] = off
				d.Condition = cond
			}
			return
		}
		rise, set := SunTimes(date, loc.Lat, loc.Lon)
		days = append(days, Day{Date: date, Condition: cond, TempMin: temp, TempMax: temp, Sunrise: rise, Sunset: set})
		fromNoon = append(fromNoon, off)
	}

	add(cur.Time.In(zone), cur.Temp, cur.Condition)
	for _, h := range hours {
		add(h.Time.In(zone), h.Temp, h.Condition)
		d := &days[len(days)-1]
		d.PrecipProb = max(d.PrecipProb, h.PrecipProb)
		d.Precip += h.Precip
		if h.WindSpeed > d.WindSpeed {
			d.WindSpeed, d.WindDir = h.WindSpeed, h.WindDir
		}
	}
	if n := len(days); n > 1 && len(hours) > 0 && hours[len(hours)-1].Time.Hour() < 18 {
		days = days[:n-1]
	}
	return days
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func first(w []owmWeather) owmWeather {
	if len(w) == 0 {
		return owmWeather{ID: 802}
	}
	return w[0]
}

func parseOpenWeatherMapAir(body []byte) *AirQuality {
	var r owmAir
	if json.Unmarshal(body, &r) != nil || len(r.List) == 0 || r.List[0].Main.AQI == 0 {
		return nil
	}
	a := r.List[0]
	return &AirQuality{Level: a.Main.AQI - 1, PM25: a.Components.PM25, PM10: a.Components.PM10}
}

func (p *openWeatherMap) Search(ctx context.Context, query string) ([]Location, error) {
	v := url.Values{}
	v.Set("q", query)
	v.Set("limit", "10")
	v.Set("appid", p.key)
	body, err := get(ctx, p.client, openWeatherMapURL+"/geo/1.0/direct?"+v.Encode())
	if err != nil {
		return nil, err
	}
	return parseOpenWeatherMapSearch(body, p.lang)
}

func parseOpenWeatherMapSearch(body []byte, lang string) ([]Location, error) {
	var places []owmPlace
	if err := json.Unmarshal(body, &places); err != nil {
		return nil, fmt.Errorf("vreme: OpenWeatherMap: %w", err)
	}
	locs := make([]Location, 0, len(places))
	for _, pl := range places {
		name := pl.Name
		if n := pl.LocalNames[lang]; n != "" && lang != "" {
			name = n
		}
		locs = append(locs, Location{Name: name, Region: pl.State, Country: pl.Country, Lat: pl.Lat, Lon: pl.Lon})
	}
	return locs, nil
}

func owmCondition(id int) Condition {
	switch {
	case id >= 200 && id < 300:
		return Thunderstorm
	case id >= 300 && id < 400:
		return Drizzle
	case id == 500 || id == 501:
		return Rain
	case id >= 502 && id <= 504:
		return HeavyRain
	case id == 511:
		return FreezingRain
	case id == 520 || id == 521:
		return Showers
	case id == 522 || id == 531:
		return HeavyRain
	case id == 600 || id == 601:
		return Snow
	case id == 602 || id == 622:
		return HeavySnow
	case id >= 611 && id <= 616:
		return Sleet
	case id == 620 || id == 621:
		return SnowShowers
	case id >= 700 && id < 800:
		return Fog
	case id == 800:
		return Clear
	case id == 801:
		return PartlyCloudy
	case id == 802 || id == 803:
		return Cloudy
	case id == 804:
		return Overcast
	}
	return Cloudy
}
