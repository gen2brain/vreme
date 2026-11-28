package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"

	"github.com/gen2brain/iup-go/iup"
	"github.com/gen2brain/vreme"
)

// Settings is the configuration saved in settings.json.
type Settings struct {
	Provider    string           `json:"provider"`
	Key         string           `json:"key,omitempty"`
	System      string           `json:"system"`
	Wind        string           `json:"wind"`
	Cities      []vreme.Location `json:"cities"`
	City        int              `json:"city"`
	Refresh     int              `json:"refresh"`
	TrayTemp    bool             `json:"tray_temp"`
	Notify      bool             `json:"notify"`
	Animations  bool             `json:"animations"`
	StartHidden bool             `json:"start_hidden"`
}

func defaultSettings() *Settings {
	return &Settings{
		Provider:   vreme.OpenMeteo,
		System:     vreme.Metric,
		Wind:       vreme.MetresPerSecond,
		Refresh:    20,
		TrayTemp:   true,
		Animations: true,
	}
}

func configDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "vreme")
}

// loadSettings reads the settings; found is false on the first run.
func loadSettings() (s *Settings, found bool) {
	s = defaultSettings()
	data, err := os.ReadFile(filepath.Join(configDir(), "settings.json"))
	if err != nil {
		return s, !errors.Is(err, os.ErrNotExist)
	}
	if err := json.Unmarshal(data, s); err != nil {
		return defaultSettings(), true
	}
	return s, true
}

func (s *Settings) save() error {
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(configDir(), "settings.json")
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

var providerIDs = []string{vreme.OpenMeteo, vreme.OpenWeatherMap}

func dropdown(items []string, selected string) iup.Ihandle {
	l := iup.List().SetAttributes("DROPDOWN=YES, EXPAND=HORIZONTAL")
	for i, it := range items {
		l.SetAttribute(strconv.Itoa(i+1), it)
	}
	l.SetAttribute("VALUE", strconv.Itoa(max(slices.Index(items, selected), 0)+1))
	return l
}

func toggle(title string, on bool) iup.Ihandle {
	t := iup.Toggle(title)
	if on {
		t.SetAttribute("VALUE", "ON")
	}
	return t
}

func selected(l iup.Ihandle, items []string) string {
	i, _ := strconv.Atoi(l.GetAttribute("VALUE"))
	if i < 1 || i > len(items) {
		return items[0]
	}
	return items[i-1]
}

func settingsDialog() {
	s := a.settings
	provider := dropdown([]string{"Open-Meteo", "OpenWeatherMap"}, map[string]string{vreme.OpenWeatherMap: "OpenWeatherMap"}[s.Provider])
	key := iup.Text().SetAttributes("EXPAND=HORIZONTAL, VISIBLECOLUMNS=18")
	key.SetAttribute("VALUE", s.Key)
	systems := []string{vreme.Metric, vreme.Imperial}
	system := dropdown([]string{"Metric (°C)", "Imperial (°F)"}, map[string]string{vreme.Imperial: "Imperial (°F)"}[s.System])
	wind := dropdown(vreme.WindUnits, s.Wind)
	refresh := iup.Text().SetAttributes("SPIN=YES, SPINMIN=5, SPINMAX=180, SPININC=5, VISIBLECOLUMNS=4")
	refresh.SetAttribute("VALUE", strconv.Itoa(max(s.Refresh, 5)))

	trayTemp := toggle("Show the temperature in the tray icon", s.TrayTemp)
	notify := toggle("Notify when the weather changes", s.Notify)
	animations := toggle("Animate rain and snow", s.Animations)
	hidden := toggle("Start hidden in the tray", s.StartHidden)
	autostart := toggle("Start at login", autostartEnabled())
	if !autostartSupported() {
		autostart.SetAttributes("VISIBLE=NO, FLOATING=YES")
	}

	ok := iup.Button("OK").SetAttributes("PADDING=12x2")
	cancel := iup.Button("Cancel").SetAttributes("PADDING=12x2")

	grid := iup.GridBox(
		iup.Label("Weather service:"), provider,
		iup.Label("OpenWeatherMap key:"), key,
		iup.Label("Units:"), system,
		iup.Label("Wind speed:"), wind,
		iup.Label("Refresh every (minutes):"), refresh,
	).SetAttributes("NUMDIV=2, SIZELIN=-1, SIZECOL=-1, ALIGNMENTLIN=ACENTER, NGAPLIN=8, NGAPCOL=10")

	dlg := iup.Dialog(iup.Vbox(
		grid,
		iup.Vbox(trayTemp, notify, animations, hidden, autostart).SetAttributes("NGAP=6"),
		iup.Hbox(iup.Fill(), ok, cancel).SetAttributes("NGAP=8"),
	).SetAttributes("NMARGIN=14x14, NGAP=14"))
	dlg.SetAttributes(map[string]string{
		"TITLE":        "Settings",
		"DIALOGFRAME":  "YES",
		"PARENTDIALOG": "vreme",
	})
	dlg.SetAttributeHandle("DEFAULTENTER", ok)
	dlg.SetAttributeHandle("DEFAULTESC", cancel)

	cancel.SetCallback("ACTION", iup.ActionFunc(func(iup.Ihandle) int { return iup.CLOSE }))
	ok.SetCallback("ACTION", iup.ActionFunc(func(iup.Ihandle) int {
		p := selected(provider, providerIDs)
		k := key.GetAttribute("VALUE")
		if p == vreme.OpenWeatherMap && k == "" {
			iup.MessageError(dlg, "OpenWeatherMap needs an API key.")
			return iup.DEFAULT
		}
		changed := p != s.Provider || k != s.Key
		s.Provider, s.Key = p, k
		s.System = selected(system, systems)
		s.Wind = selected(wind, vreme.WindUnits)
		s.Refresh, _ = strconv.Atoi(refresh.GetAttribute("VALUE"))
		s.TrayTemp = trayTemp.GetAttribute("VALUE") == "ON"
		s.Notify = notify.GetAttribute("VALUE") == "ON"
		s.Animations = animations.GetAttribute("VALUE") == "ON"
		s.StartHidden = hidden.GetAttribute("VALUE") == "ON"
		if on := autostart.GetAttribute("VALUE") == "ON"; autostartSupported() && on != autostartEnabled() {
			if err := setAutostart(on); err != nil {
				iup.MessageError(dlg, err.Error())
			}
		}
		a.save()
		a.restartTimer()
		if changed {
			a.setProvider()
			a.loadCached()
			a.refresh()
		} else {
			a.update()
		}
		return iup.CLOSE
	}))

	iup.Popup(dlg, iup.CENTERPARENT, iup.CENTERPARENT)
	dlg.Destroy()
}

func autostartSupported() bool {
	switch runtime.GOOS {
	case "linux", "freebsd", "openbsd", "netbsd", "dragonfly":
		return true
	}
	return false
}

func autostartPath() string {
	return filepath.Join(configDir(), "..", "autostart", "vreme.desktop")
}

func autostartEnabled() bool {
	_, err := os.Stat(autostartPath())
	return err == nil
}

func setAutostart(on bool) error {
	path := autostartPath()
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	entry := "[Desktop Entry]\nType=Application\nName=Vreme\nComment=Weather in the system tray\n" +
		"Exec=" + strconv.Quote(exe) + "\nIcon=io.github.gen2brain.vreme\nX-GNOME-Autostart-enabled=true\n"
	return os.WriteFile(path, []byte(entry), 0o644)
}
