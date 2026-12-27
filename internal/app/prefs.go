package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/ironpark/ggui/ui/theme"
)

// Prefs are the choices kept between runs, on this computer.
type Prefs struct {
	Theme theme.Mode `json:"theme"`
	// TextScale is the size of text, 1 for the usual.
	TextScale float64 `json:"text_scale"`
	// OpenFolders are the folders of servers that are open.
	OpenFolders []int64 `json:"open_folders,omitempty"`
	HideMembers bool    `json:"hide_members,omitempty"`
	// NoNotifications turns notifications off, and QuietNotifications
	// their sound.
	NoNotifications    bool `json:"no_notifications,omitempty"`
	QuietNotifications bool `json:"quiet_notifications,omitempty"`
}

// textScales are the sizes of text offered.
var textScales = []float64{0.8, 0.9, 1, 1.1, 1.25, 1.5}

func (p Prefs) equal(o Prefs) bool {
	return p.Theme == o.Theme && p.TextScale == o.TextScale && p.HideMembers == o.HideMembers &&
		p.NoNotifications == o.NoNotifications && p.QuietNotifications == o.QuietNotifications && slices.Equal(p.OpenFolders, o.OpenFolders)
}

// fixed puts a sensible value in place of a missing or an odd one.
func (p Prefs) fixed() Prefs {
	if !slices.Contains(theme.Modes(), p.Theme) {
		p.Theme = theme.ModeDark // as Discord is by default
	}
	if !slices.Contains(textScales, p.TextScale) {
		p.TextScale = 1
	}
	return p
}

// PrefsPath is where the choices are kept, or "" where the system says no
// place for them.
func PrefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "ggdiko", "settings.json")
}

// LoadPrefs reads the choices kept in a file. There being none is no
// error.
func LoadPrefs(path string) (Prefs, error) {
	var p Prefs
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &p)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return p.fixed(), err
}

// SavePrefs keeps the choices in a file. A crash half way leaves the old
// file whole.
func SavePrefs(path string, p Prefs) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
