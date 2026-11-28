package main

import (
	_ "embed"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/gen2brain/folio/raster"
	"github.com/gen2brain/folio/svg"
	"github.com/gen2brain/iup-go/iup"
	"github.com/gen2brain/vreme"
)

const svgDefs = `<defs>
<radialGradient id="sun" cx="0.4" cy="0.4" r="0.7"><stop offset="0" stop-color="#fff3a0"/><stop offset="0.6" stop-color="#ffc83d"/><stop offset="1" stop-color="#ff9f1c"/></radialGradient>
<radialGradient id="moon" cx="0.35" cy="0.35" r="0.8"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#cfd8ea"/></radialGradient>
<linearGradient id="cloud" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#d5dde8"/></linearGradient>
<linearGradient id="grey" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#e3e8ef"/><stop offset="1" stop-color="#9fadbd"/></linearGradient>
<linearGradient id="dark" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#b7c0cc"/><stop offset="1" stop-color="#66717f"/></linearGradient>
<linearGradient id="bolt" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fff176"/><stop offset="1" stop-color="#ffb300"/></linearGradient>
<mask id="crescent"><rect width="64" height="64" fill="#fff"/><circle cx="36" cy="16" r="13" fill="#000"/></mask>
</defs>`

const cloudPath = "M18 48H47A9.5 9.5 0 0 0 49 29.2A14 14 0 0 0 22.5 26A11 11 0 0 0 18 48Z"

func sunSVG(cx, cy, r float64) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<g stroke="#ffb627" stroke-width="%g" stroke-linecap="round">`, r/4)
	for i := range 8 {
		a := float64(i) * math.Pi / 4
		c, s := math.Cos(a), math.Sin(a)
		fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f"/>`, cx+c*(r+r*0.45), cy+s*(r+r*0.45), cx+c*(r+r*0.95), cy+s*(r+r*0.95))
	}
	fmt.Fprintf(&b, `</g><circle cx="%g" cy="%g" r="%g" fill="url(#sun)"/>`, cx, cy, r)
	return b.String()
}

func moonSVG(cx, cy, r float64) string {
	return fmt.Sprintf(`<g transform="translate(%g %g) scale(%g) translate(-26 -26)"><circle cx="26" cy="26" r="20" fill="url(#moon)" mask="url(#crescent)"/></g>`,
		cx, cy, r/20)
}

func cloudSVG(fill string, tx, ty, scale float64) string {
	return fmt.Sprintf(`<path transform="translate(%g %g) scale(%g)" d="%s" fill="url(#%s)" stroke="#000" stroke-opacity="0.08" stroke-width="1"/>`,
		tx, ty, scale, cloudPath, fill)
}

func dropsSVG(n int, color string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<g stroke="%s" stroke-width="3" stroke-linecap="round">`, color)
	xs := map[int][]float64{2: {27, 39}, 3: {23, 33, 43}, 4: {21, 29, 37, 45}}[n]
	for i, x := range xs {
		y := 52.0 + float64(i%2)*3
		fmt.Fprintf(&b, `<line x1="%g" y1="%g" x2="%g" y2="%g"/>`, x, y, x-2.5, y+6)
	}
	b.WriteString(`</g>`)
	return b.String()
}

func flakesSVG(n int) string {
	var b strings.Builder
	xs := map[int][]float64{2: {27, 39}, 3: {23, 33, 43}}[n]
	b.WriteString(`<g stroke="#ffffff" stroke-width="1.8" stroke-linecap="round">`)
	for i, x := range xs {
		y := 55.0 + float64(i%2)*3
		for k := range 3 {
			a := float64(k) * math.Pi / 3
			c, s := 3.6*math.Cos(a), 3.6*math.Sin(a)
			fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#9ec9f0"/>`, x-c, y-s, x+c, y+s)
		}
	}
	b.WriteString(`</g>`)
	return b.String()
}

func boltSVG() string {
	return `<path d="M35 42L26 55H32.5L28.5 63L41 49H34.5L39 42Z" fill="url(#bolt)" stroke="#e69500" stroke-width="0.8" stroke-linejoin="round"/>`
}

func fogSVG() string {
	return `<g stroke="#e8edf3" stroke-width="3.2" stroke-linecap="round"><line x1="14" y1="53" x2="50" y2="53"/><line x1="20" y1="59.5" x2="46" y2="59.5"/></g>`
}

// weatherSVG draws a condition on a 64 by 64 grid.
func weatherSVG(c vreme.Condition, day bool) string {
	celestial := func(cx, cy, r float64) string {
		if day {
			return sunSVG(cx, cy, r)
		}
		return moonSVG(cx, cy, r*1.1)
	}
	var body string
	switch c {
	case vreme.Clear:
		body = celestial(32, 32, 13)
	case vreme.PartlyCloudy:
		body = celestial(25, 23, 10) + cloudSVG("cloud", 8, 8, 0.86)
	case vreme.Cloudy:
		body = celestial(20, 18, 8.5) + cloudSVG("grey", -3, -8, 0.9) + cloudSVG("cloud", 7, 4, 0.9)
	case vreme.Overcast:
		body = cloudSVG("dark", -4, -8, 0.88) + cloudSVG("grey", 5, 3, 0.92)
	case vreme.Fog:
		body = cloudSVG("grey", 0, -6, 1) + fogSVG()
	case vreme.Drizzle:
		body = cloudSVG("grey", 0, -6, 1) + dropsSVG(3, "#7cc6f5")
	case vreme.Rain:
		body = cloudSVG("grey", 0, -6, 1) + dropsSVG(3, "#3fa7f0")
	case vreme.HeavyRain:
		body = cloudSVG("dark", 0, -6, 1) + dropsSVG(4, "#2b8fe0")
	case vreme.FreezingRain, vreme.Sleet:
		body = cloudSVG("grey", 0, -6, 1) + dropsSVG(2, "#3fa7f0") + `<g transform="translate(6 -1)">` + flakesSVG(2) + `</g>`
	case vreme.Snow, vreme.HeavySnow:
		body = cloudSVG("grey", 0, -6, 1) + flakesSVG(3)
	case vreme.Showers:
		body = celestial(22, 20, 8.5) + cloudSVG("grey", 2, -4, 0.95) + dropsSVG(3, "#3fa7f0")
	case vreme.SnowShowers:
		body = celestial(22, 20, 8.5) + cloudSVG("grey", 2, -4, 0.95) + flakesSVG(3)
	case vreme.Thunderstorm:
		body = cloudSVG("dark", 0, -8, 1) + boltSVG()
	default:
		body = cloudSVG("grey", 0, 0, 1)
	}
	return body
}

func svgDocument(body string) []byte {
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">` + svgDefs + body + `</svg>`)
}

func renderSVG(data []byte, size int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	d, err := svg.Load(data)
	if err != nil {
		return dst
	}
	defer d.Close()
	p, err := d.Page(0)
	if err != nil {
		return dst
	}
	b := p.Bounds()
	s := float32(size) / (b.X1 - b.X0)
	_ = p.RenderTo(dst, raster.Matrix{A: s, D: s, E: -b.X0 * s, F: -b.Y0 * s}, &svg.Options{Alpha: true})
	return dst
}

func screenScale() float64 {
	if s, err := strconv.ParseFloat(iup.GetGlobal("SCREENSCALE"), 64); err == nil && s > 0 {
		return s
	}
	return 1
}

// iconImage returns the name of the IUP image of a condition size logical units wide, rendering it once.
func iconImage(c vreme.Condition, day bool, size int) string {
	name := fmt.Sprintf("vreme-%s-%t-%d", c, day, size)
	if iup.GetHandle(name) == 0 {
		scale := screenScale()
		img := renderSVG(svgDocument(weatherSVG(c, day)), int(math.Round(float64(size)*scale)))
		iup.ImageFromImage(img).SetAttribute("SCALE", strconv.FormatFloat(scale, 'g', -1, 64)).SetHandle(name)
	}
	return name
}

//go:embed images/vreme.svg
var svgApp []byte

func loadAppIcon() {
	iup.ImageFromImage(renderSVG(svgApp, 64)).SetHandle("vreme-app")
	iup.SetGlobal("ICON", "vreme-app")
}

// trayImage draws the tray icon: the condition with the temperature over it.
func trayImage(f *vreme.Forecast, withTemp bool) image.Image {
	if f == nil {
		return renderSVG(svgDocument(cloudSVG("grey", 0, 0, 1)), 64)
	}
	c := f.Current
	if !withTemp {
		return renderSVG(svgDocument(weatherSVG(c.Condition, c.Day)), 64)
	}
	temp := a.units().Temp(c.Temp)
	size := [...]int{46, 46, 46, 38, 29}[min(len([]rune(temp)), 4)]
	text := func(dx, dy float64, fill string) string {
		return fmt.Sprintf(`<text x="%g" y="%g" text-anchor="end" font-family="sans-serif" font-weight="bold" font-size="%d" fill="%s">%s</text>`,
			63+dx, 62+dy, size, fill, temp)
	}
	var shadow strings.Builder
	for _, d := range [][2]float64{{-1.5, 0}, {1.5, 0}, {0, -1.5}, {0, 1.5}, {1.5, 1.5}} {
		shadow.WriteString(text(d[0], d[1], "#000000"))
	}
	body := `<g transform="translate(-8 -10) scale(0.8)">` + weatherSVG(c.Condition, c.Day) + `</g>` +
		`<g fill-opacity="0.55">` + shadow.String() + `</g>` + text(0, 0, "#ffffff")
	return renderSVG(svgDocument(body), 64)
}
