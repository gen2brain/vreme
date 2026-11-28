package vreme

import (
	"fmt"
	"math"
)

// Unit systems.
const (
	Metric   = "metric"
	Imperial = "imperial"
)

// Wind speed units.
const (
	MetresPerSecond = "m/s"
	KilometresHour  = "km/h"
	MilesHour       = "mph"
	Knots           = "kn"
	Beaufort        = "Bft"
)

// WindUnits lists the wind speed units.
var WindUnits = []string{MetresPerSecond, KilometresHour, MilesHour, Knots, Beaufort}

// Units formats SI values for display.
type Units struct {
	System string
	Wind   string
}

func (u Units) imperial() bool { return u.System == Imperial }

// Temperature converts degrees Celsius to the display unit.
func (u Units) Temperature(c float64) float64 {
	if u.imperial() {
		return c*9/5 + 32
	}
	return c
}

// Temp formats a temperature as whole degrees, "-3°".
func (u Units) Temp(c float64) string {
	t := math.Round(u.Temperature(c))
	if t == 0 {
		t = 0
	}
	return fmt.Sprintf("%.0f°", t)
}

// TempUnit returns "°C" or "°F".
func (u Units) TempUnit() string {
	if u.imperial() {
		return "°F"
	}
	return "°C"
}

// WindSpeed formats a speed in metres per second.
func (u Units) WindSpeed(ms float64) string {
	switch u.Wind {
	case KilometresHour:
		return fmt.Sprintf("%.0f km/h", ms*3.6)
	case MilesHour:
		return fmt.Sprintf("%.0f mph", ms*2.236936)
	case Knots:
		return fmt.Sprintf("%.0f kn", ms*1.943844)
	case Beaufort:
		return fmt.Sprintf("%d Bft", BeaufortScale(ms))
	}
	return fmt.Sprintf("%.1f m/s", ms)
}

// Pressure formats hectopascals, or inches of mercury in imperial units.
func (u Units) Pressure(hpa float64) string {
	if u.imperial() {
		return fmt.Sprintf("%.2f inHg", hpa*0.02953)
	}
	return fmt.Sprintf("%.0f hPa", hpa)
}

// Distance formats metres as kilometres or miles.
func (u Units) Distance(m float64) string {
	if u.imperial() {
		return fmt.Sprintf("%.1f mi", m/1609.344)
	}
	if m < 1000 {
		return fmt.Sprintf("%.0f m", m)
	}
	return fmt.Sprintf("%.1f km", m/1000)
}

// Precip formats millimetres, or inches in imperial units.
func (u Units) Precip(mm float64) string {
	if u.imperial() {
		return fmt.Sprintf("%.2f in", mm/25.4)
	}
	return fmt.Sprintf("%.1f mm", mm)
}

var beaufortLimits = []float64{0.5, 1.6, 3.4, 5.5, 8.0, 10.8, 13.9, 17.2, 20.8, 24.5, 28.5, 32.7}

var beaufortNames = []string{
	"calm", "light air", "light breeze", "gentle breeze", "moderate breeze", "fresh breeze",
	"strong breeze", "near gale", "gale", "strong gale", "storm", "violent storm", "hurricane",
}

// BeaufortScale returns the Beaufort force of a speed in metres per second.
func BeaufortScale(ms float64) int {
	for i, limit := range beaufortLimits {
		if ms < limit {
			return i
		}
	}
	return len(beaufortLimits)
}

// BeaufortName returns the name of a Beaufort force, "gentle breeze".
func BeaufortName(force int) string {
	return beaufortNames[min(max(force, 0), len(beaufortNames)-1)]
}

var compassPoints = []string{"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE", "S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW"}

// Compass returns the 16-point compass name of a direction in degrees, the direction the wind blows from.
func Compass(deg float64) string {
	i := int(math.Round(math.Mod(deg+360, 360)/22.5)) % 16
	return compassPoints[i]
}

// UVLevel returns the WHO name of a UV index.
func UVLevel(uv float64) string {
	switch {
	case uv < 3:
		return "Low"
	case uv < 6:
		return "Moderate"
	case uv < 8:
		return "High"
	case uv < 11:
		return "Very high"
	}
	return "Extreme"
}

// dewPoint approximates the dew point from temperature and relative humidity (Magnus formula).
func dewPoint(t, rh float64) float64 {
	rh = max(rh, 1)
	const a, b = 17.62, 243.12
	g := math.Log(rh/100) + a*t/(b+t)
	return b * g / (a - g)
}
