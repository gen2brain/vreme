package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gen2brain/iup-go/iup"
	"github.com/gen2brain/vreme"
)

type app struct {
	settings *Settings
	provider vreme.Provider
	cache    vreme.Cache

	forecast *vreme.Forecast
	err      error
	loading  bool
	notified vreme.Condition
	seq      int
	retries  int

	dlg, canvas, tray, timer, retry, anim iup.Ihandle
	view                                  view
}

var a = &app{notified: -1}

var appVersion string

func init() {
	iup.EntryPoint(main)
	if appVersion != "" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	appVersion = info.Main.Version
	for _, kv := range info.Settings {
		if kv.Key == "vcs.revision" && kv.Value != "" {
			appVersion = kv.Value[:min(len(kv.Value), 7)]
		}
	}
}

func main() {
	parseFlags()

	iup.Open()
	defer iup.Close()

	iup.SetGlobal("APPNAME", "vreme")
	iup.SetGlobal("APPID", appID)
	iup.SetGlobal("UTF8MODE", "YES")

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}
	a.cache = vreme.Cache{Dir: filepath.Join(cacheDir, "vreme")}

	s, found := loadSettings()
	a.settings = s
	a.setProvider()

	loadAppIcon()
	a.dlg = mainDialog()
	a.tray = newTray()
	if a.tray != 0 {
		iup.SetGlobal("LOCKLOOP", "YES")
	}
	a.timer = iup.Timer()
	a.timer.SetCallback("ACTION_CB", iup.TimerActionFunc(func(iup.Ihandle) int {
		a.refresh()
		return iup.DEFAULT
	}))
	a.retry = iup.Timer()
	a.retry.SetCallback("ACTION_CB", iup.TimerActionFunc(func(ih iup.Ihandle) int {
		ih.SetAttribute("RUN", "NO")
		a.refresh()
		return iup.DEFAULT
	}))
	a.anim = iup.Timer().SetAttribute("TIME", "40")
	a.anim.SetCallback("ACTION_CB", iup.TimerActionFunc(func(iup.Ihandle) int {
		a.view.step()
		iup.Redraw(a.canvas, 0)
		return iup.DEFAULT
	}))

	importing := !found && importSettings()

	if a.settings.StartHidden && a.tray != 0 {
		iup.Map(a.dlg)
	} else {
		showDialog()
	}

	a.loadCached()
	a.refresh()
	a.restartTimer()
	if len(a.settings.Cities) == 0 && !importing {
		citiesDialog()
	}
	iup.MainLoop()
}

func parseFlags() {
	name := filepath.Base(os.Args[0])
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [<command>]\n\nCommands:\n", name)
		fmt.Fprintf(os.Stderr, "\n  install\n    \tAdd Vreme to the desktop menu\n")
		fmt.Fprintf(os.Stderr, "\n  uninstall\n    \tRemove Vreme from the desktop menu\n")
		fmt.Fprintf(os.Stderr, "\n  version\n    \tPrint version\n\n")
	}
	flag.Parse()
	if flag.NArg() == 0 {
		return
	}

	var err error
	switch flag.Arg(0) {
	case "version":
		fmt.Println(name, appVersion)
	case "install":
		err = install()
	case "uninstall":
		err = uninstall()
	default:
		flag.Usage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// runOnMain runs fn on the main loop; safe from any goroutine.
func runOnMain(fn func()) {
	iup.PostMessage(a.canvas, "run", 0, fn)
}

func (a *app) setProvider() {
	p, err := vreme.NewProvider(a.settings.Provider, a.settings.Key, "", nil)
	if err != nil {
		a.err = err
		p, _ = vreme.NewProvider(vreme.OpenMeteo, "", "", nil)
	}
	a.provider = p
}

func (a *app) units() vreme.Units {
	return vreme.Units{System: a.settings.System, Wind: a.settings.Wind}
}

func (a *app) city() (vreme.Location, bool) {
	c := a.settings.Cities
	if len(c) == 0 {
		return vreme.Location{}, false
	}
	return c[min(max(a.settings.City, 0), len(c)-1)], true
}

func (a *app) loadCached() {
	loc, ok := a.city()
	if !ok {
		a.forecast = nil
		a.update()
		return
	}
	a.forecast = a.cache.Load(cmp.Or(a.settings.Provider, vreme.OpenMeteo), loc)
	if a.forecast != nil && a.notified < 0 {
		a.notified = a.forecast.Current.Condition
	}
	a.update()
}

// refresh fetches the forecast of the selected city in the background.
func (a *app) refresh() {
	loc, ok := a.city()
	if !ok {
		return
	}
	a.seq++
	seq := a.seq
	a.loading = true
	iup.Redraw(a.canvas, 0)
	p := a.provider
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		f, err := p.Forecast(ctx, loc)
		if err == nil {
			if err := a.cache.Save(f); err != nil {
				log.Println(err)
			}
		}
		runOnMain(func() {
			if seq != a.seq {
				return
			}
			a.loading = false
			a.err = err
			a.retry.SetAttribute("RUN", "NO")
			if err != nil {
				log.Println(err)
				a.scheduleRetry()
			} else {
				a.retries = 0
				a.forecast = f
				a.maybeNotify()
			}
			a.update()
		})
	}()
}

var retryDelays = []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute}

// scheduleRetry fetches again after a failure, sooner than the refresh interval.
func (a *app) scheduleRetry() {
	d := retryDelays[min(a.retries, len(retryDelays)-1)]
	a.retries++
	if d >= time.Duration(max(a.settings.Refresh, 5))*time.Minute {
		return
	}
	a.retry.SetAttribute("TIME", fmt.Sprint(d.Milliseconds()))
	a.retry.SetAttribute("RUN", "YES")
}

func (a *app) restartTimer() {
	minutes := max(a.settings.Refresh, 5)
	a.timer.SetAttribute("RUN", "NO")
	a.timer.SetAttribute("TIME", fmt.Sprint(minutes*60*1000))
	a.timer.SetAttribute("RUN", "YES")
}

// update refreshes everything that shows the forecast.
func (a *app) update() {
	a.view.reset(a.forecast, a.settings.Animations)
	a.animate()
	a.updateTray()
	if f := a.forecast; f != nil {
		a.dlg.SetAttribute("TITLE", fmt.Sprintf("%s %s - Vreme", f.Location.Name, a.units().Temp(f.Current.Temp)))
	} else {
		a.dlg.SetAttribute("TITLE", "Vreme")
	}
	iup.Redraw(a.canvas, 0)
}

// animate runs the animation timer while the window shows rain, snow or stars.
func (a *app) animate() {
	a.anim.SetAttribute("RUN", yesNo(a.settings.Animations && a.view.animated() && dialogVisible()))
}

func yesNo(b bool) string {
	if b {
		return "YES"
	}
	return "NO"
}

func (a *app) maybeNotify() {
	f := a.forecast
	prev := a.notified
	a.notified = f.Current.Condition
	if !a.settings.Notify || prev < 0 || prev == f.Current.Condition {
		return
	}
	n := iup.Notify()
	n.SetAttribute("TITLE", f.Location.Name)
	n.SetAttribute("BODY", fmt.Sprintf("%s, %s", capitalize(f.Current.Description), a.units().Temp(f.Current.Temp)))
	n.SetAttribute("ICON", iconImage(f.Current.Condition, f.Current.Day, 48))
	n.SetAttribute("TIMEOUT", "10000")
	n.SetCallback("DISMISS_CB", iup.NotifyDismissFunc(func(ih iup.Ihandle, _ int) int {
		ih.Destroy()
		return iup.DEFAULT
	}))
	n.SetAttribute("SHOW", "YES")
}

func (a *app) selectCity(i int) {
	if i == a.settings.City || i < 0 || i >= len(a.settings.Cities) {
		return
	}
	a.settings.City = i
	a.notified = -1
	a.save()
	a.loadCached()
	a.refresh()
	rebuildTrayMenu()
}

func (a *app) save() {
	if err := a.settings.save(); err != nil {
		log.Println(err)
	}
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

func dialogVisible() bool {
	return a.dlg != 0 && a.dlg.GetAttribute("VISIBLE") == "YES"
}

func showDialog() {
	iup.ShowXY(a.dlg, iup.CENTER, iup.CENTER)
}

func hideDialog() {
	if a.tray == 0 {
		quit()
		return
	}
	iup.Hide(a.dlg)
}

func toggleDialog() {
	if dialogVisible() {
		hideDialog()
	} else {
		showDialog()
	}
}

func quit() {
	if a.tray != 0 {
		a.tray.SetAttribute("VISIBLE", "NO")
	}
	iup.ExitLoop()
}

// importSettings takes over the API key, the units and the cities on the first run.
func importSettings() bool {
	f, err := os.Open(vreme.ImportPath())
	if err != nil {
		return false
	}
	m, err := vreme.ReadImport(f)
	f.Close()
	if err != nil || len(m.Cities) == 0 {
		return false
	}
	s := a.settings
	s.Key, s.System, s.Wind = m.Key, m.System, m.Wind
	a.save()
	p := a.provider
	go func() {
		var found []vreme.Location
		for _, c := range m.Cities {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			locs, err := p.Search(ctx, c.Name)
			cancel()
			if err != nil {
				log.Println(err)
				continue
			}
			for _, l := range locs {
				if strings.EqualFold(l.Country, c.Country) {
					found = append(found, l)
					break
				}
			}
		}
		runOnMain(func() {
			if len(found) == 0 || len(a.settings.Cities) > 0 {
				return
			}
			a.settings.Cities = found
			a.settings.City = 0
			a.save()
			rebuildTrayMenu()
			a.loadCached()
			a.refresh()
		})
	}()
	return true
}
