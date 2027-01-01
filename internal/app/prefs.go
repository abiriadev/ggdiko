package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

// Prefs are the choices kept between runs, on this computer.
type Prefs struct {
	Theme ThemeChoice `json:"theme"`
	// TextScale is the size of text, 1 for the usual.
	TextScale float64 `json:"text_scale"`
	// The choices of a Shape.
	Density        Density `json:"density"`
	Compact        bool    `json:"compact_messages"`
	CompactAvatars bool    `json:"compact_avatars"`
	FontSize       float64 `json:"font_size"`
	GroupGap       float64 `json:"group_gap"`
	Hour24         bool    `json:"hour_24"`
	Hour12         bool    `json:"hour_12,omitempty"`
	SendButton     bool    `json:"send_button"`
	PlainNames     bool    `json:"plain_names"`
	RoleDots       bool    `json:"role_dots,omitempty"`
	OpenSpoilers   bool    `json:"open_spoilers,omitempty"`
	PlainStyles    bool    `json:"plain_styles,omitempty"`
	UnderlineLinks bool    `json:"underline_links,omitempty"`
	PlainDraft     bool    `json:"plain_draft,omitempty"`
	StillMotion    bool    `json:"still_motion,omitempty"`
	DarkSide       bool    `json:"dark_side,omitempty"`
	// OpenFolders are the folders of servers that are open.
	OpenFolders []int64 `json:"open_folders,omitempty"`
	HideMembers bool    `json:"hide_members,omitempty"`
	// SideWidth is how wide the servers and the channels are together.
	SideWidth float64 `json:"side_width,omitempty"`
	// ChatWidth is how wide what is written beside a call is.
	ChatWidth float64 `json:"chat_width,omitempty"`
	// HideMuted are the servers whose muted channels are not listed.
	HideMuted []uint64 `json:"hide_muted,omitempty"`
	// VoiceOpen are the servers whose voice channels are listed though
	// they are not followed, and LiveHidden the events whose notice was
	// put away.
	VoiceOpen  []uint64 `json:"voice_open,omitempty"`
	LiveHidden []uint64 `json:"live_hidden,omitempty"`
	// ChoseChannels is whether the note over the channels to choose from
	// was put away.
	ChoseChannels bool `json:"chose_channels,omitempty"`
	// OrderTold is whether it is not to be said again that channels are
	// moved only where all are shown.
	OrderTold bool `json:"order_told,omitempty"`
	// Folded are the categories whose channels are put away.
	Folded []uint64 `json:"folded,omitempty"`
	// SkinTone is that of the emoji, and EmojiUses how often each was
	// used, by its name or its ID.
	SkinTone  int            `json:"skin_tone,omitempty"`
	EmojiUses map[string]int `json:"emoji_uses,omitempty"`
	// Trusted are the sites whose links are followed without asking.
	Trusted []string `json:"trusted,omitempty"`
	// WebTold are the channels where the word that they show on the web was
	// put away.
	WebTold []uint64 `json:"web_told,omitempty"`
	// NoNotifications turns notifications off, and QuietNotifications
	// their sound.
	NoNotifications    bool `json:"no_notifications,omitempty"`
	QuietNotifications bool `json:"quiet_notifications,omitempty"`
	// ShareSound sends what the computer plays with a shared screen.
	ShareSound bool `json:"share_sound,omitempty"`
	// NoBadge leaves the count of what waits off the program's icon.
	NoBadge bool `json:"no_badge,omitempty"`
	// Sound is how a call sounds.
	Sound SoundPrefs `json:"sound,omitzero"`
	// Heard is how others are heard, by their IDs, where that was
	// changed, and NoNews the voice channels whose new messages do not
	// show beside the call.
	Heard  map[string]Heard `json:"heard,omitempty"`
	NoNews []uint64         `json:"no_news,omitempty"`
	// Left is where each account was, by its ID.
	Left map[uint64]LeftOff `json:"left,omitempty"`
}

// SoundPrefs are the choices about the sound of a call: the devices by
// their IDs, "" for the system's own, how loud the others are, 0 for as
// they come, and whether the echo of the speaker is left in the
// microphone.
type SoundPrefs struct {
	Mic     string  `json:"mic,omitempty"`
	Speaker string  `json:"speaker,omitempty"`
	Volume  float64 `json:"volume,omitempty"`
	// MicVolume is how loud the microphone is sent, 0 for as it is.
	MicVolume float64 `json:"mic_volume,omitempty"`
	KeepEcho  bool    `json:"keep_echo,omitempty"`
	// KeepNoise leaves the noise around the microphone in its sound.
	KeepNoise bool `json:"keep_noise,omitempty"`
	// Quiet is how much less than all of it the sounds and voice messages
	// in channels are played, up to 1 for not at all.
	Quiet float64 `json:"quiet,omitempty"`
}

// textScales are the sizes of text offered.
var textScales = []float64{0.8, 0.9, 1, 1.1, 1.25, 1.5}

// DefaultPrefs are the choices of one who has made none: Discord's own.
func DefaultPrefs() Prefs {
	p := Prefs{Theme: ThemeDark, TextScale: 1, SideWidth: sideWidth, ChatWidth: chatWidth}
	p.setShape(defaultShape)
	return p
}

// shape is the choices of p that lay the client out.
func (p Prefs) shape() Shape {
	return Shape{
		Density: p.Density, Compact: p.Compact, CompactAvatars: p.CompactAvatars, FontSize: p.FontSize,
		GroupGap: p.GroupGap, Hour24: p.Hour24, Hour12: p.Hour12, SendButton: p.SendButton, PlainNames: p.PlainNames,
		RoleDots: p.RoleDots, OpenSpoilers: p.OpenSpoilers, UnderlineLinks: p.UnderlineLinks, PlainDraft: p.PlainDraft,
		StillMotion: p.StillMotion, DarkSide: p.DarkSide, PlainStyles: p.PlainStyles,
	}
}

func (p *Prefs) setShape(s Shape) {
	p.Density, p.Compact, p.CompactAvatars, p.FontSize = s.Density, s.Compact, s.CompactAvatars, s.FontSize
	p.GroupGap, p.Hour24, p.SendButton, p.PlainNames = s.GroupGap, s.Hour24, s.SendButton, s.PlainNames
	p.RoleDots, p.OpenSpoilers, p.UnderlineLinks, p.PlainDraft = s.RoleDots, s.OpenSpoilers, s.UnderlineLinks, s.PlainDraft
	p.StillMotion, p.Hour12, p.DarkSide, p.PlainStyles = s.StillMotion, s.Hour12, s.DarkSide, s.PlainStyles
}

func (p Prefs) equal(o Prefs) bool {
	return p.Theme == o.Theme && p.TextScale == o.TextScale && p.shape() == o.shape() && p.HideMembers == o.HideMembers && p.SideWidth == o.SideWidth && p.ChatWidth == o.ChatWidth &&
		p.NoNotifications == o.NoNotifications && p.QuietNotifications == o.QuietNotifications && p.ShareSound == o.ShareSound && p.NoBadge == o.NoBadge && p.Sound == o.Sound && slices.Equal(p.OpenFolders, o.OpenFolders) && slices.Equal(p.HideMuted, o.HideMuted) && slices.Equal(p.Folded, o.Folded) && p.ChoseChannels == o.ChoseChannels && p.OrderTold == o.OrderTold && slices.Equal(p.VoiceOpen, o.VoiceOpen) && slices.Equal(p.LiveHidden, o.LiveHidden) &&
		p.SkinTone == o.SkinTone && maps.Equal(p.EmojiUses, o.EmojiUses) && slices.Equal(p.Trusted, o.Trusted) && slices.Equal(p.WebTold, o.WebTold) &&
		maps.Equal(p.Heard, o.Heard) && slices.Equal(p.NoNews, o.NoNews) && maps.EqualFunc(p.Left, o.Left, LeftOff.equal)
}

// fixed puts Discord's own value in place of an odd one.
func (p Prefs) fixed() Prefs {
	d := DefaultPrefs()
	if !slices.Contains(themeChoices, p.Theme) {
		p.Theme = d.Theme
	}
	if !slices.Contains(textScales, p.TextScale) {
		p.TextScale = d.TextScale
	}
	if !slices.Contains(densities, p.Density) {
		p.Density = d.Density
	}
	if !slices.Contains(fontSizes, p.FontSize) {
		p.FontSize = d.FontSize
	}
	if !slices.Contains(groupGaps, p.GroupGap) {
		p.GroupGap = d.GroupGap
	}
	p.SkinTone = min(max(p.SkinTone, 0), 5)
	if p.SideWidth < sideMin || p.SideWidth > sideMax {
		p.SideWidth = d.SideWidth
	}
	if p.ChatWidth < chatLeast {
		p.ChatWidth = d.ChatWidth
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
	// What the file does not say stays as Discord has it.
	p := DefaultPrefs()
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &p)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return DefaultPrefs(), err
	}
	return p.fixed(), nil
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
