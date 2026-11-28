package vreme

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Cache keeps the last forecast of each location on disk.
type Cache struct {
	Dir string
}

func (c Cache) path(provider string, loc Location) string {
	return filepath.Join(c.Dir, fmt.Sprintf("%s_%.4f_%.4f.json", provider, loc.Lat, loc.Lon))
}

// Load returns the cached forecast for loc from provider, nil when there is none.
func (c Cache) Load(provider string, loc Location) *Forecast {
	b, err := os.ReadFile(c.path(provider, loc))
	if err != nil {
		return nil
	}
	var f Forecast
	if json.Unmarshal(b, &f) != nil {
		return nil
	}
	return &f
}

// Save writes f to the cache.
func (c Cache) Save(f *Forecast) error {
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	p := c.path(f.Provider, f.Location)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
