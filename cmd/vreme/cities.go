package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gen2brain/iup-go/iup"
	"github.com/gen2brain/vreme"
)

func locationLabel(l vreme.Location) string {
	parts := []string{l.Name}
	if l.Region != "" && l.Region != l.Name {
		parts = append(parts, l.Region)
	}
	if l.Country != "" {
		parts = append(parts, l.Country)
	}
	return strings.Join(parts, ", ")
}

func fillList(l iup.Ihandle, locs []vreme.Location) {
	l.SetAttribute("REMOVEITEM", "ALL")
	for _, loc := range locs {
		l.SetAttribute("APPENDITEM", locationLabel(loc))
	}
}

func listIndex(l iup.Ihandle) int {
	i, _ := strconv.Atoi(l.GetAttribute("VALUE"))
	return i - 1
}

// citiesDialog searches for places and edits the list of saved cities.
func citiesDialog() {
	var results []vreme.Location
	s := a.settings
	current, _ := a.city()

	query := iup.Text().SetAttributes(`EXPAND=HORIZONTAL, CUEBANNER="City name"`)
	search := iup.Button("Search").SetAttributes("PADDING=10x2")
	found := iup.List().SetAttributes("EXPAND=YES, VISIBLELINES=5, VISIBLECOLUMNS=26")
	add := iup.Button("Add").SetAttributes("PADDING=10x2, ACTIVE=NO")
	status := iup.Label("").SetAttributes("EXPAND=HORIZONTAL")

	saved := iup.List().SetAttributes("EXPAND=YES, VISIBLELINES=6, VISIBLECOLUMNS=26")
	up := iup.Button("Up").SetAttributes("EXPAND=HORIZONTAL")
	down := iup.Button("Down").SetAttributes("EXPAND=HORIZONTAL")
	remove := iup.Button("Remove").SetAttributes("EXPAND=HORIZONTAL")
	closeBtn := iup.Button("Close").SetAttributes("PADDING=12x2")

	dlg := iup.Dialog(iup.Vbox(
		iup.Hbox(query, search).SetAttributes("NGAP=6, ALIGNMENT=ACENTER"),
		found,
		iup.Hbox(status, add).SetAttributes("NGAP=6, ALIGNMENT=ACENTER"),
		iup.Label("Saved cities:"),
		iup.Hbox(saved, iup.Vbox(up, down, remove).SetAttributes("NGAP=4")).SetAttributes("NGAP=6"),
		iup.Hbox(iup.Fill(), closeBtn),
	).SetAttributes("NMARGIN=14x14, NGAP=8"))
	dlg.SetAttributes(map[string]string{"TITLE": "Cities", "PARENTDIALOG": "vreme"})
	dlg.SetAttributeHandle("DEFAULTENTER", search)
	dlg.SetAttributeHandle("DEFAULTESC", closeBtn)
	iup.Map(dlg)
	fillList(saved, s.Cities)

	seq := 0
	search.SetCallback("ACTION", iup.ActionFunc(func(iup.Ihandle) int {
		q := strings.TrimSpace(query.GetAttribute("VALUE"))
		if q == "" {
			return iup.DEFAULT
		}
		seq++
		n := seq
		status.SetAttribute("TITLE", "Searching...")
		p := a.provider
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			locs, err := p.Search(ctx, q)
			runOnMain(func() {
				if n != seq || iup.GetHandle("vreme-cities") != dlg {
					return
				}
				results = locs
				fillList(found, locs)
				add.SetAttribute("ACTIVE", "NO")
				switch {
				case err != nil:
					status.SetAttribute("TITLE", err.Error())
				case len(locs) == 0:
					status.SetAttribute("TITLE", "Nothing found.")
				default:
					status.SetAttribute("TITLE", fmt.Sprintf("%d found", len(locs)))
					found.SetAttribute("VALUE", "1")
					add.SetAttribute("ACTIVE", "YES")
				}
			})
		}()
		return iup.DEFAULT
	}))

	changed := func(sel int) {
		fillList(saved, s.Cities)
		if sel >= 0 && sel < len(s.Cities) {
			saved.SetAttribute("VALUE", strconv.Itoa(sel+1))
		}
		a.save()
		rebuildTrayMenu()
	}

	addSelected := func() {
		i := listIndex(found)
		if i < 0 || i >= len(results) {
			return
		}
		s.Cities = append(s.Cities, results[i])
		changed(len(s.Cities) - 1)
		if len(s.Cities) == 1 {
			s.City = 0
			a.loadCached()
			a.refresh()
		}
	}
	add.SetCallback("ACTION", iup.ActionFunc(func(iup.Ihandle) int {
		addSelected()
		return iup.DEFAULT
	}))
	found.SetCallback("DBLCLICK_CB", iup.DblclickFunc(func(iup.Ihandle, int, string) int {
		addSelected()
		return iup.DEFAULT
	}))

	move := func(delta int) {
		i := listIndex(saved)
		j := i + delta
		if i < 0 || j < 0 || j >= len(s.Cities) {
			return
		}
		s.Cities[i], s.Cities[j] = s.Cities[j], s.Cities[i]
		changed(j)
	}
	up.SetCallback("ACTION", iup.ActionFunc(func(iup.Ihandle) int { move(-1); return iup.DEFAULT }))
	down.SetCallback("ACTION", iup.ActionFunc(func(iup.Ihandle) int { move(1); return iup.DEFAULT }))
	remove.SetCallback("ACTION", iup.ActionFunc(func(iup.Ihandle) int {
		i := listIndex(saved)
		if i < 0 || i >= len(s.Cities) {
			return iup.DEFAULT
		}
		s.Cities = append(s.Cities[:i], s.Cities[i+1:]...)
		changed(min(i, len(s.Cities)-1))
		return iup.DEFAULT
	}))
	closeBtn.SetCallback("ACTION", iup.ActionFunc(func(iup.Ihandle) int { return iup.CLOSE }))

	iup.SetHandle("vreme-cities", dlg)
	iup.Popup(dlg, iup.CENTERPARENT, iup.CENTERPARENT)
	iup.SetHandle("vreme-cities", 0)
	dlg.Destroy()

	s.City = 0
	for i, c := range s.Cities {
		if c == current {
			s.City = i
		}
	}
	a.save()
	if now, ok := a.city(); !ok || now != current {
		a.notified = -1
		a.loadCached()
		a.refresh()
	}
	rebuildTrayMenu()
}
