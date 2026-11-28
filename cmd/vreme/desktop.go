package main

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const appID = "io.github.gen2brain.vreme"

//go:embed dist/linux/io.github.gen2brain.vreme.desktop
var desktopEntry string

func xdgDesktop() bool {
	switch runtime.GOOS {
	case "linux", "freebsd", "openbsd", "netbsd", "dragonfly":
		return true
	}
	return false
}

func dataDir() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share"), nil
}

// execQuote quotes path for the Exec key of a desktop entry when it needs it.
func execQuote(path string) string {
	if !strings.ContainsAny(path, " \t\n\"'\\`$<>~|&;*?#()") {
		return path
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`)
	return `"` + r.Replace(path) + `"`
}

// entry returns the desktop entry that starts the running executable.
func entry(extra string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return strings.Replace(desktopEntry, "\nExec=vreme\n", "\nExec="+execQuote(exe)+"\n", 1) + extra, nil
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func installPaths() (desktop, icon string, err error) {
	dir, err := dataDir()
	if err != nil {
		return "", "", err
	}
	return filepath.Join(dir, "applications", appID+".desktop"),
		filepath.Join(dir, "icons", "hicolor", "scalable", "apps", appID+".svg"), nil
}

var errNoXDG = errors.New("install and uninstall are for Linux and BSD desktops")

// install adds the application to the desktop menu of the user.
func install() error {
	if !xdgDesktop() {
		return errNoXDG
	}
	desktop, icon, err := installPaths()
	if err != nil {
		return err
	}
	e, err := entry("")
	if err != nil {
		return err
	}
	if err := writeFile(icon, svgApp); err != nil {
		return err
	}
	return writeFile(desktop, []byte(e))
}

// uninstall removes what install added.
func uninstall() error {
	if !xdgDesktop() {
		return errNoXDG
	}
	desktop, icon, err := installPaths()
	if err != nil {
		return err
	}
	return errors.Join(removeFile(desktop), removeFile(icon))
}

func autostartPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "autostart", appID+".desktop")
}

func autostartEnabled() bool {
	_, err := os.Stat(autostartPath())
	return err == nil
}

func setAutostart(on bool) error {
	path := autostartPath()
	if path == "" {
		return errors.New("no configuration directory")
	}
	if !on {
		return removeFile(path)
	}
	e, err := entry("X-GNOME-Autostart-enabled=true\n")
	if err != nil {
		return err
	}
	return writeFile(path, []byte(e))
}
