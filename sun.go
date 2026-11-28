package vreme

import (
	"math"
	"time"
)

// SunTimes returns the sunrise and sunset of the day date falls in at lat, lon.
// Both are zero during polar day or night.
func SunTimes(date time.Time, lat, lon float64) (rise, set time.Time) {
	const rad = math.Pi / 180
	noon := time.Date(date.Year(), date.Month(), date.Day(), 12, 0, 0, 0, date.Location())
	jd := float64(noon.Unix())/86400 + 2440587.5
	n := math.Round(jd - 2451545.0 + 0.0008)
	mean := n - lon/360
	m := math.Mod(357.5291+0.98560028*mean, 360)
	c := 1.9148*math.Sin(m*rad) + 0.02*math.Sin(2*m*rad) + 0.0003*math.Sin(3*m*rad)
	l := math.Mod(m+c+180+102.9372, 360)
	transit := 2451545.0 + mean + 0.0053*math.Sin(m*rad) - 0.0069*math.Sin(2*l*rad)
	decl := math.Asin(math.Sin(l*rad) * math.Sin(23.4397*rad))
	cosw := (math.Sin(-0.833*rad) - math.Sin(lat*rad)*math.Sin(decl)) / (math.Cos(lat*rad) * math.Cos(decl))
	if cosw < -1 || cosw > 1 {
		return time.Time{}, time.Time{}
	}
	w := math.Acos(cosw) / rad / 360
	toTime := func(j float64) time.Time {
		return time.Unix(int64(math.Round((j-2440587.5)*86400)), 0).In(date.Location())
	}
	return toTime(transit - w), toTime(transit + w)
}
