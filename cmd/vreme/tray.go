package main

import (
	"fmt"
	"strings"

	"github.com/gen2brain/iup-go/iup"
	"github.com/gen2brain/vreme"
)

var trayImageSeq int

// newTray creates the tray icon, or returns 0 when the desktop has no notification area.
func newTray() iup.Ihandle {
	t := iup.Tray()
	if t.GetAttribute("AVAILABLE") == "NO" {
		t.Destroy()
		return 0
	}
	t.SetCallback("TRAYCLICK_CB", iup.TrayClickFunc(func(_ iup.Ihandle, but, pressed, _ int) int {
		if but == 1 && pressed == 1 {
			toggleDialog()
		}
		return iup.DEFAULT
	}))
	a.tray = t
	buildTrayMenu()
	return t
}

func rebuildTrayMenu() {
	if a.tray != 0 {
		runOnMain(buildTrayMenu)
	}
}

func buildTrayMenu() {
	old := iup.GetHandle("vreme-traymenu")

	items := []iup.Ihandle{
		menuItem("Show or Hide", toggleDialog),
		menuItem("Refresh", a.refresh),
		iup.MenuSeparator(),
	}
	for i, c := range a.settings.Cities {
		it := menuItem(c.String(), func() { a.selectCity(i) })
		if i == a.settings.City {
			it.SetAttribute("VALUE", "ON")
		}
		items = append(items, it)
	}
	if len(a.settings.Cities) > 0 {
		items = append(items, iup.MenuSeparator())
	}
	items = append(items,
		menuItem("Cities...", citiesDialog),
		menuItem("Settings...", settingsDialog),
		iup.MenuSeparator(),
		menuItem("Quit", quit),
	)
	m := iup.Menu(items...).SetAttribute("RADIO", "NO")
	m.SetHandle("vreme-traymenu")
	iup.Map(m)
	a.tray.SetAttribute("MENU", "vreme-traymenu")
	if old != 0 {
		old.Destroy()
	}
}

func menuItem(title string, fn func()) iup.Ihandle {
	return iup.MenuItem(title).SetCallback("ACTION", iup.ActionFunc(func(iup.Ihandle) int {
		fn()
		return iup.DEFAULT
	}))
}

func (a *app) updateTray() {
	if a.tray == 0 {
		return
	}
	trayImageSeq++
	name := fmt.Sprintf("vreme-tray-%d", trayImageSeq%2)
	if old := iup.GetHandle(name); old != 0 {
		iup.SetHandle(name, 0)
		defer old.Destroy()
	}
	iup.ImageFromImage(trayImage(a.forecast, a.settings.TrayTemp)).SetHandle(name)
	a.tray.SetAttribute("IMAGE", name)
	a.tray.SetAttribute("TIP", a.trayTip())
	a.tray.SetAttribute("VISIBLE", "YES")
}

func (a *app) trayTip() string {
	f := a.forecast
	if f == nil {
		if loc, ok := a.city(); ok {
			return loc.Name + ": loading"
		}
		return "Vreme"
	}
	u := a.units()
	c := f.Current
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s, %s\n", f.Location.Name, u.Temp(c.Temp), c.Description)
	fmt.Fprintf(&b, "Feels like %s, wind %s %s\n", u.Temp(c.FeelsLike), u.WindSpeed(c.WindSpeed), vreme.Compass(c.WindDir))
	fmt.Fprintf(&b, "Updated %s", f.Fetched.Format("15:04"))
	return b.String()
}
