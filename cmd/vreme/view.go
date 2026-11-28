package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/gen2brain/iup-go/iup"
	"github.com/gen2brain/vreme"
)

const (
	viewWidth  = 880
	viewHeight = 580
	pad        = 18
	leftWidth  = 372
)

type rect struct{ x1, y1, x2, y2 int }

func (r rect) contains(x, y int) bool { return x >= r.x1 && x <= r.x2 && y >= r.y1 && y <= r.y2 }

type particle struct{ x, y, speed, size, phase float64 }

type view struct {
	f *vreme.Forecast

	city, refresh, settings rect
	chart                   rect
	chartXs                 []int
	chartHours              []vreme.Hour
	days                    []rect

	hoverHour, hoverDay int

	particles []particle
	flash     float64
	tick      int
}

type painter struct {
	ih   iup.Ihandle
	face string
}

func (p painter) font(size int, bold bool) {
	style := ""
	if bold {
		style = "Bold "
	}
	p.ih.SetAttribute("DRAWFONT", fmt.Sprintf("%s, %s-%d", p.face, style, size))
}

func (p painter) color(c string) {
	p.ih.SetAttribute("DRAWCOLOR", c)
}

func (p painter) fill(c string) {
	p.ih.SetAttribute("DRAWSTYLE", "FILL")
	p.color(c)
}

func (p painter) textSize(s string) (int, int) {
	return iup.DrawGetTextSize(p.ih, s)
}

// text draws s with a soft shadow; align is ALEFT, ACENTER or ARIGHT inside the box x..x+w.
func (p painter) text(s string, x, y, w int, align string, c string) {
	p.ih.SetAttribute("DRAWTEXTALIGNMENT", align)
	if w <= 0 {
		w, _ = p.textSize(s)
	}
	_, h := p.textSize(s)
	p.color("0 0 0 60")
	iup.DrawText(p.ih, s, x+1, y+1, w, h)
	p.color(c)
	iup.DrawText(p.ih, s, x, y, w, h)
}

func (p painter) card(r rect, alpha int) {
	p.fill(fmt.Sprintf("255 255 255 %d", alpha))
	iup.DrawRoundedRectangle(p.ih, r.x1, r.y1, r.x2, r.y2, 14)
}

const (
	white = "255 255 255"
	soft  = "255 255 255 200"
	faint = "255 255 255 150"
)

// sky returns the top and bottom background colors for the weather and the time of day.
func sky(f *vreme.Forecast) (string, string) {
	if f == nil {
		return "58 96 150", "120 160 205"
	}
	c := f.Current
	twilight := false
	if d, ok := f.Today(time.Now()); ok && !d.Sunrise.IsZero() {
		now := time.Now()
		twilight = absDuration(now.Sub(d.Sunrise)) < 45*time.Minute || absDuration(now.Sub(d.Sunset)) < 45*time.Minute
	}
	switch {
	case c.Condition == vreme.Thunderstorm:
		return "38 40 66", "86 90 120"
	case !c.Day && c.Condition <= vreme.PartlyCloudy:
		return "10 16 42", "44 60 108"
	case !c.Day:
		return "26 32 48", "62 72 92"
	case twilight && c.Condition <= vreme.Cloudy:
		return "52 70 130", "238 150 92"
	case c.Condition <= vreme.PartlyCloudy:
		return "36 114 214", "126 190 245"
	case c.Condition == vreme.Cloudy:
		return "78 112 152", "150 176 204"
	case c.Condition == vreme.Snow || c.Condition == vreme.HeavySnow || c.Condition == vreme.SnowShowers:
		return "96 124 158", "170 190 214"
	case c.Condition.Wet():
		return "60 78 100", "120 138 160"
	}
	return "92 104 122", "158 168 182"
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// tempColor maps a temperature in degrees Celsius to a color from icy blue to hot red.
func tempColor(t float64) string {
	stops := []struct {
		t       float64
		r, g, b float64
	}{
		{-15, 120, 160, 255}, {0, 110, 205, 250}, {10, 130, 220, 150}, {20, 245, 210, 80}, {30, 245, 140, 60}, {40, 230, 70, 70},
	}
	if t <= stops[0].t {
		s := stops[0]
		return fmt.Sprintf("%.0f %.0f %.0f", s.r, s.g, s.b)
	}
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].t {
			a, b := stops[i-1], stops[i]
			k := (t - a.t) / (b.t - a.t)
			return fmt.Sprintf("%.0f %.0f %.0f", a.r+(b.r-a.r)*k, a.g+(b.g-a.g)*k, a.b+(b.b-a.b)*k)
		}
	}
	s := stops[len(stops)-1]
	return fmt.Sprintf("%.0f %.0f %.0f", s.r, s.g, s.b)
}

func (v *view) reset(f *vreme.Forecast, animate bool) {
	v.f = f
	v.hoverHour, v.hoverDay = -1, -1
	v.particles = nil
	if f == nil || !animate {
		return
	}
	c := f.Current.Condition
	n := 0
	switch {
	case c == vreme.HeavyRain || c == vreme.Thunderstorm:
		n = 140
	case c == vreme.Drizzle:
		n = 50
	case c.Wet():
		n = 90
	case !f.Current.Day && c <= vreme.PartlyCloudy:
		n = 70
	}
	for range n {
		v.particles = append(v.particles, particle{
			x:     rand.Float64() * viewWidth * 1.2,
			y:     rand.Float64() * viewHeight,
			speed: 0.6 + rand.Float64()*0.6,
			size:  0.5 + rand.Float64(),
			phase: rand.Float64() * 2 * math.Pi,
		})
	}
}

func (v *view) animated() bool { return len(v.particles) > 0 }

func (v *view) snowy() bool {
	c := v.f.Current.Condition
	return c == vreme.Snow || c == vreme.HeavySnow || c == vreme.SnowShowers || c == vreme.Sleet
}

func (v *view) starry() bool {
	return !v.f.Current.Day && v.f.Current.Condition <= vreme.PartlyCloudy
}

func (v *view) step() {
	if v.f == nil {
		return
	}
	v.tick++
	switch {
	case v.starry():
	case v.snowy():
		for i := range v.particles {
			p := &v.particles[i]
			p.y += p.speed * 1.4
			p.x += math.Sin(p.phase+float64(v.tick)/30) * 0.5
			if p.y > viewHeight+5 {
				p.y, p.x = -5, rand.Float64()*viewWidth*1.2
			}
		}
	default:
		for i := range v.particles {
			p := &v.particles[i]
			p.y += p.speed * 14
			p.x -= p.speed * 3
			if p.y > viewHeight+20 {
				p.y, p.x = -20, rand.Float64()*viewWidth*1.2
			}
		}
	}
	if v.f.Current.Condition == vreme.Thunderstorm {
		v.flash = max(v.flash-0.08, 0)
		if rand.IntN(160) == 0 {
			v.flash = 1
		}
	}
}

func (v *view) drawParticles(p painter, w, h int) {
	if !v.animated() {
		return
	}
	switch {
	case v.starry():
		p.ih.SetAttribute("DRAWSTYLE", "FILL")
		for _, s := range v.particles {
			if s.y > float64(h)*0.6 {
				continue
			}
			alpha := 90 + 120*(0.5+0.5*math.Sin(s.phase+float64(v.tick)/12*s.speed))
			p.color(fmt.Sprintf("255 255 240 %.0f", alpha))
			x, y, r := int(s.x*float64(w)/(viewWidth*1.2)), int(s.y), int(math.Round(s.size))
			iup.DrawEllipse(p.ih, x-r, y-r, x+r, y+r)
		}
	case v.snowy():
		p.ih.SetAttribute("DRAWSTYLE", "FILL")
		for _, s := range v.particles {
			x, y, r := int(s.x*float64(w)/(viewWidth*1.2)), int(s.y*float64(h)/viewHeight), int(1+s.size*1.5)
			p.color("255 255 255 170")
			iup.DrawEllipse(p.ih, x-r, y-r, x+r, y+r)
		}
	default:
		p.ih.SetAttribute("DRAWSTYLE", "STROKE")
		p.ih.SetAttribute("DRAWLINEWIDTH", "1")
		p.color("210 225 245 90")
		for _, s := range v.particles {
			x, y := int(s.x*float64(w)/(viewWidth*1.2)), int(s.y*float64(h)/viewHeight)
			l := 8 + s.size*8
			iup.DrawLine(p.ih, x, y, x-int(l*0.2), y+int(l))
		}
	}
	if v.flash > 0 {
		p.fill(fmt.Sprintf("255 255 255 %.0f", v.flash*70))
		iup.DrawRectangle(p.ih, 0, 0, w, h)
	}
}

func (v *view) draw(ih iup.Ihandle) {
	iup.DrawBegin(ih)
	defer iup.DrawEnd(ih)
	w, h := iup.DrawGetSize(ih)
	p := painter{ih: ih, face: iup.GetGlobal("DEFAULTFONTFACE")}

	top, bottom := sky(v.f)
	iup.DrawLinearGradient(ih, 0, 0, w, h, 270, top, bottom)
	if v.f != nil {
		v.drawParticles(p, w, h)
	}

	v.drawHeader(p, w)
	if v.f == nil {
		msg := "Loading..."
		switch {
		case a.err != nil:
			msg = fmt.Sprintf("%s: %v", a.provider.Name(), a.err)
			if a.retry.GetAttribute("RUN") == "YES" {
				msg += "\nTrying again shortly."
			}
		case len(a.settings.Cities) == 0:
			msg = "Add a city to see its weather."
		}
		p.font(16, false)
		p.text(msg, pad, h/2-10, w-2*pad, "ACENTER", white)
		return
	}
	v.drawNow(p)
	v.drawDetails(p)
	v.drawSun(p, h)
	v.drawHourly(p, w)
	v.drawDaily(p, w, h)
}

func (v *view) drawHeader(p painter, w int) {
	name := "Vreme"
	if loc, ok := a.city(); ok {
		name = loc.Name
	}
	p.font(22, true)
	tw, th := p.textSize(name)
	p.text(name, pad, pad-2, 0, "ALEFT", white)
	ax, ay := pad+tw+8, pad-2+th/2
	p.fill(soft)
	iup.DrawPolygon(p.ih, []int{ax, ay - 3, ax + 10, ay - 3, ax + 5, ay + 3}, 3)
	v.city = rect{pad - 4, pad - 4, ax + 14, pad + th}

	status := ""
	switch {
	case a.loading && v.f == nil:
		status = "Updating..."
	case a.err != nil && v.f != nil:
		status = fmt.Sprintf("Offline, showing %s", v.f.Fetched.Format("Jan 2 15:04"))
	case v.f != nil:
		status = fmt.Sprintf("%s  ·  %s", v.f.Fetched.Format("Updated 15:04"), a.provider.Name())
		if a.loading {
			status = "Updating...  ·  " + a.provider.Name()
		}
	}
	p.font(12, false)
	p.text(status, pad, pad+th+2, 0, "ALEFT", faint)

	size := 22
	v.settings = rect{w - pad - size, pad, w - pad, pad + size}
	v.refresh = rect{w - pad - 2*size - 14, pad, w - pad - size - 14, pad + size}
	drawGlyph(p, glyphSettings, v.settings)
	drawGlyph(p, glyphRefresh, v.refresh)
}

func (v *view) drawNow(p painter) {
	f := v.f
	c := f.Current
	u := a.units()
	y := 84
	iup.DrawImage(p.ih, iconImage(c.Condition, c.Day, 128), pad-6, y-8, 128, 128)

	x := pad + 136
	p.font(68, true)
	temp := u.Temp(c.Temp)
	_, th := p.textSize(temp)
	p.text(temp, x, y-6, 0, "ALEFT", white)

	p.font(16, true)
	p.text(capitalize(c.Description), x, y+th-8, leftWidth-x, "ALEFT", white)
	p.font(13, false)
	line := "Feels like " + u.Temp(c.FeelsLike)
	if d, ok := f.Today(time.Now()); ok {
		line += fmt.Sprintf("   H %s  L %s", u.Temp(d.TempMax), u.Temp(d.TempMin))
	}
	p.text(line, x, y+th+14, leftWidth-x, "ALEFT", soft)
}

type tile struct {
	label, value, sub string
	draw              func(r rect)
}

func (v *view) drawDetails(p painter) {
	f := v.f
	c := f.Current
	u := a.units()

	precipProb := ""
	if hs := f.Upcoming(time.Now(), 1); len(hs) > 0 {
		precipProb = fmt.Sprintf("%.0f%% chance", hs[0].PrecipProb)
	}
	uv, uvSub := "-", ""
	if c.HasUV {
		uv, uvSub = fmt.Sprintf("%.1f", c.UV), vreme.UVLevel(c.UV)
	}
	air, airSub := "-", ""
	if f.Air != nil {
		air, airSub = f.Air.Label(), fmt.Sprintf("PM2.5 %.0f", f.Air.PM25)
	}
	wind := u.WindSpeed(c.WindSpeed)
	windSub := vreme.Compass(c.WindDir)
	if c.WindGust > c.WindSpeed {
		windSub += ", gusts " + u.WindSpeed(c.WindGust)
	}

	tiles := []tile{
		{"WIND", wind, windSub, func(r rect) { drawArrow(p, r.x2-20, r.y1+20, c.WindDir) }},
		{"HUMIDITY", fmt.Sprintf("%.0f%%", c.Humidity), "Dew point " + u.Temp(c.DewPoint), nil},
		{"PRESSURE", u.Pressure(c.Pressure), "", nil},
		{"VISIBILITY", u.Distance(c.Visibility), "", nil},
		{"CLOUDS", fmt.Sprintf("%.0f%%", c.Clouds), "", nil},
		{"PRECIPITATION", u.Precip(c.Precip), precipProb, nil},
		{"UV INDEX", uv, uvSub, nil},
		{"AIR QUALITY", air, airSub, nil},
		{"BEAUFORT", fmt.Sprint(vreme.BeaufortScale(c.WindSpeed)), capitalize(vreme.BeaufortName(vreme.BeaufortScale(c.WindSpeed))), nil},
	}
	const gap, th = 8, 62
	tw := (leftWidth - 2*gap) / 3
	y0 := 236
	for i, t := range tiles {
		x := pad + (i%3)*(tw+gap)
		y := y0 + (i/3)*(th+gap)
		r := rect{x, y, x + tw, y + th}
		p.card(r, 34)
		p.font(10, true)
		p.text(t.label, x+10, y+8, 0, "ALEFT", faint)
		p.font(16, true)
		p.text(t.value, x+10, y+22, tw-14, "ALEFT", white)
		if t.sub != "" {
			p.font(11, false)
			p.ih.SetAttribute("DRAWTEXTELLIPSIS", "YES")
			p.text(t.sub, x+10, y+43, tw-14, "ALEFT", soft)
			p.ih.SetAttribute("DRAWTEXTELLIPSIS", "NO")
		}
		if t.draw != nil {
			t.draw(r)
		}
	}
}

// drawArrow draws a small arrow pointing where the wind blows to.
func drawArrow(p painter, cx, cy int, from float64) {
	iup.DrawSave(p.ih)
	iup.DrawTranslate(p.ih, float64(cx), float64(cy))
	iup.DrawRotate(p.ih, -(from + 180))
	iup.DrawPathBegin(p.ih)
	iup.DrawPathMoveToF(p.ih, 0, -9)
	iup.DrawPathLineToF(p.ih, 6, 7)
	iup.DrawPathLineToF(p.ih, 0, 3)
	iup.DrawPathLineToF(p.ih, -6, 7)
	iup.DrawPathClose(p.ih)
	iup.DrawSetSourceSolid(p.ih, soft)
	iup.DrawPathFill(p.ih, iup.DRAW_RULE_WINDING)
	iup.DrawRestore(p.ih)
}

func (v *view) drawSun(p painter, h int) {
	d, ok := v.f.Today(time.Now())
	r := rect{pad, 452, pad + leftWidth, h - pad}
	if r.y2-r.y1 < 70 {
		return
	}
	p.card(r, 34)
	p.font(10, true)
	p.text("SUN", r.x1+10, r.y1+8, 0, "ALEFT", faint)
	if !ok || d.Sunrise.IsZero() {
		p.font(14, true)
		p.text("No sunrise today", r.x1+10, r.y1+30, 0, "ALEFT", white)
		return
	}
	zone := v.f.Zone()
	rise, set := d.Sunrise.In(zone), d.Sunset.In(zone)
	length := set.Sub(rise)
	p.font(11, false)
	p.text(fmt.Sprintf("Daylight %dh %02dm", int(length.Hours()), int(length.Minutes())%60), r.x1+10, r.y1+8, r.x2-r.x1-20, "ARIGHT", soft)

	cx := (r.x1 + r.x2) / 2
	base := r.y2 - 24
	rx := float64(r.x2-r.x1)/2 - 70
	ry := float64(base - r.y1 - 26)

	p.ih.SetAttribute("DRAWLINEWIDTH", "1")
	p.color("255 255 255 90")
	iup.DrawLine(p.ih, r.x1+12, base, r.x2-12, base)

	arc := func(t0, t1 float64) {
		iup.DrawPathBegin(p.ih)
		for i := 0; i <= 40; i++ {
			t := t0 + (t1-t0)*float64(i)/40
			x := float64(cx) - rx*math.Cos(t*math.Pi)
			y := float64(base) - ry*math.Sin(t*math.Pi)
			if i == 0 {
				iup.DrawPathMoveToF(p.ih, x, y)
			} else {
				iup.DrawPathLineToF(p.ih, x, y)
			}
		}
	}
	p.ih.SetAttribute("DRAWSTYLE", "STROKE_DASH")
	arc(0, 1)
	iup.DrawSetSourceSolid(p.ih, "255 255 255 110")
	iup.DrawPathStroke(p.ih)
	p.ih.SetAttribute("DRAWSTYLE", "STROKE")

	now := time.Now().In(zone)
	t := float64(now.Sub(rise)) / float64(length)
	if t > 0 && t < 1 {
		p.ih.SetAttribute("DRAWLINEWIDTH", "3")
		arc(0, t)
		iup.DrawSetSourceSolid(p.ih, "255 214 102")
		iup.DrawPathStroke(p.ih)
		p.ih.SetAttribute("DRAWLINEWIDTH", "1")
		sx := int(float64(cx) - rx*math.Cos(t*math.Pi))
		sy := int(float64(base) - ry*math.Sin(t*math.Pi))
		iup.DrawRadialGradientStops(p.ih, sx, sy, 14, []string{"255 240 160 255", "255 200 60 200", "255 200 60 0"}, []float32{0, 0.45, 1})
	}

	p.font(14, true)
	p.text(rise.Format("15:04"), r.x1+10, base-22, 0, "ALEFT", white)
	p.text(set.Format("15:04"), r.x2-70, base-22, 60, "ARIGHT", white)
	p.font(10, false)
	p.text("Sunrise", r.x1+10, base+4, 0, "ALEFT", faint)
	p.text("Sunset", r.x2-70, base+4, 60, "ARIGHT", faint)
}

func (v *view) drawHourly(p painter, w int) {
	f := v.f
	u := a.units()
	x0 := pad + leftWidth + 22
	r := rect{x0, 70, w - pad, 300}
	p.card(r, 30)
	p.font(10, true)
	p.text("NEXT 24 HOURS", r.x1+12, r.y1+10, 0, "ALEFT", faint)

	now := time.Now()
	hours := f.Upcoming(now, 25)
	if len(hours) > 1 && hours[1].Time.Sub(hours[0].Time) > time.Hour {
		hours = f.Upcoming(now, 9)
	}
	if len(hours) < 2 {
		return
	}
	every := 3
	if hours[1].Time.Sub(hours[0].Time) > time.Hour {
		every = 1
	}
	left, right := r.x1+28, r.x2-28
	step := float64(right-left) / float64(len(hours)-1)
	cy0, cy1 := r.y1+90, r.y1+136
	lo, hi := hours[0].Temp, hours[0].Temp
	for _, h := range hours {
		lo, hi = min(lo, h.Temp), max(hi, h.Temp)
	}
	xs := make([]float64, len(hours))
	ys := make([]float64, len(hours))
	for i, h := range hours {
		xs[i] = float64(left) + step*float64(i)
		ys[i] = float64(cy0+cy1) / 2
		if hi > lo {
			ys[i] = float64(cy1) - (h.Temp-lo)/(hi-lo)*float64(cy1-cy0)
		}
	}
	v.chart = rect{r.x1, r.y1 + 26, r.x2, r.y2}
	v.chartHours = hours
	v.chartXs = v.chartXs[:0]
	for _, x := range xs {
		v.chartXs = append(v.chartXs, int(x))
	}

	pathCurve := func() {
		iup.DrawPathMoveToF(p.ih, xs[0], ys[0])
		n := len(xs)
		for i := 0; i < n-1; i++ {
			i0, i3 := max(i-1, 0), min(i+2, n-1)
			c1x, c1y := xs[i]+(xs[i+1]-xs[i0])/6, ys[i]+(ys[i+1]-ys[i0])/6
			c2x, c2y := xs[i+1]-(xs[i3]-xs[i])/6, ys[i+1]-(ys[i3]-ys[i])/6
			iup.DrawPathCurveToF(p.ih, c1x, c1y, c2x, c2y, xs[i+1], ys[i+1])
		}
	}

	barBase := r.y2 - 28
	barMax := 24
	p.ih.SetAttribute("DRAWSTYLE", "FILL")
	for i, h := range hours {
		if h.PrecipProb < 1 {
			continue
		}
		bh := int(math.Round(h.PrecipProb / 100 * float64(barMax)))
		bw := max(int(step*0.55), 3)
		x := int(xs[i]) - bw/2
		p.color("120 196 255 150")
		iup.DrawRoundedRectangle(p.ih, x, barBase-bh, x+bw, barBase, 2)
	}

	iup.DrawPathBegin(p.ih)
	pathCurve()
	fillBase := cy1 + 18
	iup.DrawPathLineToF(p.ih, xs[len(xs)-1], float64(fillBase))
	iup.DrawPathLineToF(p.ih, xs[0], float64(fillBase))
	iup.DrawPathClose(p.ih)
	iup.DrawSetSourceLinearGradient(p.ih, left, cy0, right, fillBase, 270, []string{"255 255 255 80", "255 255 255 0"}, nil)
	iup.DrawPathFill(p.ih, iup.DRAW_RULE_WINDING)

	iup.DrawPathBegin(p.ih)
	pathCurve()
	p.ih.SetAttribute("DRAWLINEWIDTH", "3")
	iup.DrawSetSourceLinearGradient(p.ih, left, cy0, right, cy1, 0, []string{tempColor(hours[0].Temp), tempColor(hours[len(hours)/2].Temp), tempColor(hours[len(hours)-1].Temp)}, nil)
	iup.DrawPathStroke(p.ih)
	iup.DrawResetSource(p.ih)
	p.ih.SetAttribute("DRAWLINEWIDTH", "1")

	for i, h := range hours {
		if i%every != 0 {
			continue
		}
		x := int(xs[i])
		iup.DrawImage(p.ih, iconImage(h.Condition, h.Day, 34), x-17, r.y1+26, 34, 34)
		p.font(13, true)
		p.text(u.Temp(h.Temp), x-30, int(ys[i])-24, 60, "ACENTER", white)
		p.fill(white)
		iup.DrawEllipse(p.ih, x-3, int(ys[i])-3, x+3, int(ys[i])+3)
		label := h.Time.In(f.Zone()).Format("15h")
		if i == 0 && !h.Time.After(now) {
			label = "Now"
		}
		p.font(11, false)
		p.text(label, x-30, r.y2-24, 60, "ACENTER", soft)
		if h.PrecipProb >= 20 {
			p.font(10, true)
			p.text(fmt.Sprintf("%.0f%%", h.PrecipProb), x-30, barBase-barMax-13, 60, "ACENTER", "190 228 255")
		}
	}

	if i := v.hoverHour; i >= 0 && i < len(hours) {
		h := hours[i]
		x := int(xs[i])
		p.ih.SetAttribute("DRAWSTYLE", "STROKE_DOT")
		p.color("255 255 255 160")
		iup.DrawLine(p.ih, x, r.y1+28, x, barBase)
		p.ih.SetAttribute("DRAWSTYLE", "STROKE")
		p.fill(white)
		iup.DrawEllipse(p.ih, x-5, int(ys[i])-5, x+5, int(ys[i])+5)

		lines := []string{
			h.Time.In(f.Zone()).Format("Mon 15:04"),
			fmt.Sprintf("%s, feels %s", u.Temp(h.Temp), u.Temp(h.FeelsLike)),
			fmt.Sprintf("Rain %.0f%%, %s", h.PrecipProb, u.Precip(h.Precip)),
			fmt.Sprintf("Wind %s %s", u.WindSpeed(h.WindSpeed), vreme.Compass(h.WindDir)),
		}
		p.font(12, false)
		bw := 0
		for _, l := range lines {
			lw, _ := p.textSize(l)
			bw = max(bw, lw)
		}
		bw += 20
		bh := len(lines)*17 + 12
		bx := min(max(x-bw/2, r.x1+4), r.x2-bw-4)
		by := r.y1 + 26
		p.fill("20 30 50 210")
		iup.DrawRoundedRectangle(p.ih, bx, by, bx+bw, by+bh, 8)
		for j, l := range lines {
			if j == 0 {
				p.font(12, true)
			} else {
				p.font(12, false)
			}
			p.text(l, bx+10, by+7+j*17, 0, "ALEFT", white)
		}
	}
}

func (v *view) drawDaily(p painter, w, h int) {
	f := v.f
	u := a.units()
	x0 := pad + leftWidth + 22
	r := rect{x0, 312, w - pad, h - pad}
	p.card(r, 30)
	p.font(10, true)
	p.text(fmt.Sprintf("%d-DAY FORECAST", len(f.Daily)), r.x1+12, r.y1+10, 0, "ALEFT", faint)
	if len(f.Daily) == 0 {
		return
	}
	lo, hi := f.Daily[0].TempMin, f.Daily[0].TempMax
	for _, d := range f.Daily {
		lo, hi = min(lo, d.TempMin), max(hi, d.TempMax)
	}
	top := r.y1 + 28
	rowH := float64(r.y2-top-6) / float64(len(f.Daily))
	v.days = v.days[:0]
	zone := f.Zone()
	today, _ := f.Today(time.Now())
	for i, d := range f.Daily {
		y := top + int(float64(i)*rowH)
		row := rect{r.x1 + 4, y, r.x2 - 4, top + int(float64(i+1)*rowH)}
		v.days = append(v.days, row)
		if i == v.hoverDay {
			p.fill("255 255 255 30")
			iup.DrawRoundedRectangle(p.ih, row.x1, row.y1, row.x2, row.y2, 8)
		}
		mid := (row.y1 + row.y2) / 2
		name := d.Date.In(zone).Format("Mon")
		if d.Date.Equal(today.Date) {
			name = "Today"
		}
		p.font(14, true)
		p.text(name, r.x1+14, mid-9, 0, "ALEFT", white)
		icon := min(int(rowH), 34)
		iup.DrawImage(p.ih, iconImage(d.Condition, true, icon), r.x1+70, mid-icon/2, icon, icon)
		if d.PrecipProb >= 10 {
			p.font(11, true)
			p.text(fmt.Sprintf("%.0f%%", d.PrecipProb), r.x1+112, mid-8, 40, "ALEFT", "190 228 255")
		}

		barL, barR := r.x1+200, r.x2-56
		p.font(14, false)
		p.text(u.Temp(d.TempMin), barL-50, mid-9, 40, "ARIGHT", soft)
		p.font(14, true)
		p.text(u.Temp(d.TempMax), barR+10, mid-9, 40, "ALEFT", white)

		p.fill("0 0 0 50")
		iup.DrawRoundedRectangle(p.ih, barL, mid-3, barR, mid+3, 3)
		pos := func(t float64) int {
			if hi <= lo {
				return (barL + barR) / 2
			}
			return barL + int((t-lo)/(hi-lo)*float64(barR-barL))
		}
		s1, s2 := pos(d.TempMin), max(pos(d.TempMax), pos(d.TempMin)+6)
		iup.DrawSetClipRoundedRect(p.ih, s1, mid-3, s2, mid+3, 3)
		iup.DrawLinearGradient(p.ih, s1, mid-3, s2, mid+3, 0, tempColor(d.TempMin), tempColor(d.TempMax))
		iup.DrawResetClip(p.ih)
		if name == "Today" {
			cx := pos(f.Current.Temp)
			p.fill(white)
			iup.DrawEllipse(p.ih, cx-4, mid-4, cx+4, mid+4)
		}
	}
}

func (v *view) dayTip(i int) string {
	f := v.f
	if f == nil || i < 0 || i >= len(f.Daily) {
		return ""
	}
	d := f.Daily[i]
	u := a.units()
	zone := f.Zone()
	lines := []string{
		d.Date.In(zone).Format("Monday, January 2"),
		fmt.Sprintf("%s to %s", u.Temp(d.TempMin), u.Temp(d.TempMax)),
		fmt.Sprintf("Precipitation %s, %.0f%% chance", u.Precip(d.Precip), d.PrecipProb),
		fmt.Sprintf("Wind up to %s %s", u.WindSpeed(d.WindSpeed), vreme.Compass(d.WindDir)),
	}
	if d.HasUV {
		lines = append(lines, fmt.Sprintf("UV index %.1f, %s", d.UV, strings.ToLower(vreme.UVLevel(d.UV))))
	}
	if !d.Sunrise.IsZero() {
		lines = append(lines, fmt.Sprintf("Sunrise %s, sunset %s", d.Sunrise.In(zone).Format("15:04"), d.Sunset.In(zone).Format("15:04")))
	}
	return strings.Join(lines, "\n")
}

const (
	glyphRefresh  = "M17.65 6.35C16.2 4.9 14.21 4 12 4c-4.42 0-7.99 3.58-7.99 8s3.57 8 7.99 8c3.73 0 6.84-2.55 7.73-6h-2.08c-.82 2.33-3.04 4-5.65 4-3.31 0-6-2.69-6-6s2.69-6 6-6c1.66 0 3.14.69 4.22 1.78L13 11h7V4l-2.35 2.35z"
	glyphSettings = "M19.14 12.94c.04-.3.06-.61.06-.94 0-.32-.02-.64-.07-.94l2.03-1.58c.18-.14.23-.41.12-.61l-1.92-3.32c-.12-.22-.37-.29-.59-.22l-2.39.96c-.5-.38-1.03-.7-1.62-.94l-.36-2.54c-.04-.24-.24-.41-.48-.41h-3.84c-.24 0-.43.17-.47.41l-.36 2.54c-.59.24-1.13.57-1.62.94l-2.39-.96c-.22-.08-.47 0-.59.22L2.74 8.87c-.12.21-.08.47.12.61l2.03 1.58c-.05.3-.09.63-.09.94s.02.64.07.94l-2.03 1.58c-.18.14-.23.41-.12.61l1.92 3.32c.12.22.37.29.59.22l2.39-.96c.5.38 1.03.7 1.62.94l.36 2.54c.05.24.24.41.48.41h3.84c.24 0 .44-.17.47-.41l.36-2.54c.59-.24 1.13-.56 1.62-.94l2.39.96c.22.08.47 0 .59-.22l1.92-3.32c.12-.22.07-.47-.12-.61l-2.01-1.58zM12 15.6c-1.98 0-3.6-1.62-3.6-3.6s1.62-3.6 3.6-3.6 3.6 1.62 3.6 3.6-1.62 3.6-3.6 3.6z"
)

var glyphPaths = map[string]iup.Ihandle{}

// drawGlyph fills a 24x24 Material icon path scaled into r.
func drawGlyph(p painter, d string, r rect) {
	path, ok := glyphPaths[d]
	if !ok {
		path = iup.DrawPathCreate()
		iup.DrawPathSetSvg(path, d)
		glyphPaths[d] = path
	}
	iup.DrawSave(p.ih)
	iup.DrawTranslate(p.ih, float64(r.x1), float64(r.y1))
	iup.DrawScale(p.ih, float64(r.x2-r.x1)/24, float64(r.y2-r.y1)/24)
	iup.DrawSetPath(p.ih, path)
	iup.DrawSetSourceSolid(p.ih, soft)
	iup.DrawPathFill(p.ih, iup.DRAW_RULE_WINDING)
	iup.DrawRestore(p.ih)
}

func mainDialog() iup.Ihandle {
	cv := iup.Canvas().SetAttributes(fmt.Sprintf("RASTERSIZE=%dx%d, BORDER=NO, SCROLLBAR=NO", viewWidth, viewHeight))
	a.canvas = cv
	cv.SetCallback("ACTION", iup.ActionFunc(func(ih iup.Ihandle) int {
		a.view.draw(ih)
		return iup.DEFAULT
	}))
	cv.SetCallback("POSTMESSAGE_CB", iup.PostMessageFunc(func(_ iup.Ihandle, _ string, _ int, p any) int {
		if fn, ok := p.(func()); ok {
			fn()
		}
		return iup.DEFAULT
	}))
	cv.SetCallback("MOTION_CB", iup.MotionFunc(func(ih iup.Ihandle, x, y int, _ string) int {
		v := &a.view
		hour, day := -1, -1
		if v.f != nil && v.chart.contains(x, y) && len(v.chartXs) > 0 {
			best := math.MaxInt
			for i, cx := range v.chartXs {
				if d := abs(cx - x); d < best {
					best, hour = d, i
				}
			}
		}
		if v.f != nil {
			for i, r := range v.days {
				if r.contains(x, y) {
					day = i
				}
			}
		}
		if hour != v.hoverHour || day != v.hoverDay {
			if day != v.hoverDay {
				ih.SetAttribute("TIP", v.dayTip(day))
				ih.SetAttribute("TIPVISIBLE", yesNo(day >= 0))
			}
			v.hoverHour, v.hoverDay = hour, day
			iup.Redraw(ih, 0)
		}
		cursor := "ARROW"
		if v.city.contains(x, y) || v.refresh.contains(x, y) || v.settings.contains(x, y) {
			cursor = "HAND"
		}
		if ih.GetAttribute("CURSOR") != cursor {
			ih.SetAttribute("CURSOR", cursor)
		}
		return iup.DEFAULT
	}))
	cv.SetCallback("LEAVEWINDOW_CB", iup.LeaveWindowFunc(func(ih iup.Ihandle) int {
		if a.view.hoverHour >= 0 || a.view.hoverDay >= 0 {
			a.view.hoverHour, a.view.hoverDay = -1, -1
			iup.Redraw(ih, 0)
		}
		return iup.DEFAULT
	}))
	cv.SetCallback("BUTTON_CB", iup.ButtonFunc(func(ih iup.Ihandle, button, pressed, x, y int, _ string) int {
		if button != iup.BUTTON1 || pressed != 0 {
			return iup.DEFAULT
		}
		v := &a.view
		switch {
		case v.refresh.contains(x, y):
			a.refresh()
		case v.settings.contains(x, y):
			settingsDialog()
		case v.city.contains(x, y):
			cityMenu(ih, v.city)
		}
		return iup.DEFAULT
	}))

	dlg := iup.Dialog(cv).SetAttributes(map[string]string{
		"TITLE":  "Vreme",
		"ICON":   "vreme-app",
		"SHRINK": "YES",
	})
	dlg.SetHandle("vreme")
	dlg.SetCallback("CLOSE_CB", iup.CloseFunc(func(iup.Ihandle) int {
		hideDialog()
		return iup.IGNORE
	}))
	dlg.SetCallback("SHOW_CB", iup.ShowFunc(func(_ iup.Ihandle, state int) int {
		switch state {
		case iup.SHOW, iup.RESTORE:
			a.animate()
		case iup.HIDE, iup.MINIMIZE:
			a.anim.SetAttribute("RUN", "NO")
		}
		return iup.DEFAULT
	}))
	dlg.SetCallback("K_ANY", iup.KAnyFunc(func(_ iup.Ihandle, key int) int {
		switch key {
		case iup.K_F5, iup.XKeyCtrl(iup.K_r):
			a.refresh()
		case iup.K_ESC:
			hideDialog()
		}
		return iup.DEFAULT
	}))
	return dlg
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// cityMenu pops up the saved cities under the city name.
func cityMenu(cv iup.Ihandle, r rect) {
	var items []iup.Ihandle
	for i, c := range a.settings.Cities {
		it := menuItem(c.String(), func() { a.selectCity(i) })
		if i == a.settings.City {
			it.SetAttribute("VALUE", "ON")
		}
		items = append(items, it)
	}
	if len(items) > 0 {
		items = append(items, iup.MenuSeparator())
	}
	items = append(items, menuItem("Edit cities...", citiesDialog))
	m := iup.Menu(items...)
	var sx, sy int
	fmt.Sscanf(cv.GetAttribute("SCREENPOSITION"), "%d,%d", &sx, &sy)
	iup.Popup(m, sx+r.x1, sy+r.y2+4)
	m.Destroy()
}
