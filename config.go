package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// config is the user configuration stored in
// $XDG_CONFIG_HOME/tablonch/config.toml (usually ~/.config/tablonch/config.toml).
// The file is created with default content on the first run.
type config struct {
	// Language selects the interface language; see i18n.go for the list.
	Language string `toml:"language"`
	// Terminal overrides the terminal emulator used for "!" quick commands (empty = $TERMINAL or auto-detect).
	Terminal string `toml:"terminal"`
	// BinDirs lists extra directories scanned for executables, in addition to $PATH.
	BinDirs []string `toml:"bin_dirs"`
	// Favorites lists entries pinned to the top of the list.
	Favorites []string `toml:"favorites"`
	// Custom lists user-defined entries.
	Custom []customEntry `toml:"custom"`
	// Theme controls colors, fonts, indents, hints and frames of the GUI.
	Theme themeConfig `toml:"theme"`
}

// customEntry is a manually added launcher entry.
type customEntry struct {
	Name     string   `toml:"name"`
	Command  string   `toml:"command"`
	Keywords []string `toml:"keywords"`
}

// themeConfig is the [theme] table. Every color entry is optional: an empty
// string means "take this color from the GTK theme"; an explicit value is
// #rgb / #rrggbb / #rrggbbaa / rgb() / rgba() / alpha(). The value "gtk"
// explicitly forces the GTK lookup.
type themeConfig struct {
	Window    themeWindow    `toml:"window"`
	Colors    themeColors    `toml:"colors"`
	Fonts     themeFonts     `toml:"fonts"`
	Indents   themeIndents   `toml:"indents"`
	Frames    themeFrames    `toml:"frames"`
	Title     themeTitle     `toml:"title"`
	Hints     themeHints     `toml:"hints"`
	Icons     themeIcons     `toml:"icons"`
	Scrolling themeScrolling `toml:"scrolling"`
}

// themeWindow is the initial window size. The window is freely resizable.
type themeWindow struct {
	Width  int `toml:"width"`
	Height int `toml:"height"`
}

// themeColors are the semantic colors of the interface. Empty means GTK.
type themeColors struct {
	Background      string `toml:"background"`
	Panel           string `toml:"panel"`
	Foreground      string `toml:"foreground"`
	Accent          string `toml:"accent"`
	AccentText      string `toml:"accent_text"`
	Selection       string `toml:"selection"`
	SelectionText   string `toml:"selection_text"`
	Border          string `toml:"border"`
	BorderUnfocused string `toml:"border_unfocused"`
	Hint            string `toml:"hint"`
	Error           string `toml:"error"`
}

// themeFonts controls the text faces and sizes (sizes are in sp; 0 = auto).
type themeFonts struct {
	// Family is the UI font family. Empty takes the family from GTK's
	// gtk-font-name (fallback: "sans").
	Family string `toml:"family"`
	// Size is the body text size. 0 takes GTK's font size scaled to sp.
	Size int `toml:"size"`
	// SearchFamily and SearchSize override the font inside the search field.
	SearchFamily string `toml:"search_family"`
	SearchSize   int    `toml:"search_size"`
	// TitleSize overrides the header size (0 = Size + 6).
	TitleSize int `toml:"title_size"`
	// HintSize overrides the footer size (0 = Size - 2).
	HintSize int `toml:"hint_size"`
}

// themeIndents are paddings and margins in dp.
type themeIndents struct {
	// Window is the margin between the window edge and the content.
	Window int `toml:"window"`
	// Content is the vertical gap between the header, search field, list and footer.
	Content int `toml:"content"`
	// Search is the horizontal padding between the search frame and its text
	// (the indent of the main field of the search field).
	Search int `toml:"search"`
	// SearchVertical is the vertical padding inside the search frame.
	SearchVertical int `toml:"search_vertical"`
	// Row is the horizontal padding inside a result row.
	Row int `toml:"row"`
	// RowVertical is the vertical padding of a result row.
	RowVertical int `toml:"row_vertical"`
}

// themeFrames toggles and styles the frames drawn around interface elements.
// The title and the hints have their own frame switches in [theme.title] and
// [theme.hints]; this table configures the shared look and the search/list
// frames.
type themeFrames struct {
	// Enabled is the master switch: false draws no frames at all.
	Enabled bool `toml:"enabled"`
	Search  bool `toml:"search"`
	List    bool `toml:"list"`
	// Width is the frame stroke width in dp.
	Width int `toml:"width"`
	// Radius is the frame corner radius in dp. 0 draws square corners.
	Radius int `toml:"radius"`
}

// themeTitle controls the header at the top of the window.
type themeTitle struct {
	// Show toggles the whole header on/off.
	Show bool `toml:"show"`
	// Text replaces the default title ("Tablonch"); empty means the app name.
	Text string `toml:"text"`
	// Frame draws a frame around the header. It is still subject to the
	// [theme.frames] master switch.
	Frame bool `toml:"frame"`
}

// themeHints controls the footer hints and the search placeholder.
type themeHints struct {
	// Show toggles the whole footer on/off (text and frame).
	Show bool `toml:"show"`
	// Frame draws a frame around the footer hints.
	Frame bool `toml:"frame"`
	// Text replaces the translated keyboard hint in the footer ("" = translation).
	Text string `toml:"text"`
	// SearchPlaceholder replaces the placeholder shown in the empty search field.
	SearchPlaceholder string `toml:"search_placeholder"`
}

// themeIcons controls the application icons shown in the result rows.
type themeIcons struct {
	// Enabled toggles icons on/off; when disabled, rows show the plain text
	// layout without the icon column.
	Enabled bool `toml:"enabled"`
	// Size is the icon size in dp.
	Size int `toml:"size"`
	// Theme overrides the icon theme used for lookups. Empty means the icon
	// theme named by GTK's gtk-icon-theme-name setting (fallback: hicolor).
	Theme string `toml:"theme"`
	// Custom maps application names (or binary names/commands) to icon files.
	Custom []customIcon `toml:"custom"`
}

// customIcon assigns a custom icon file to a matching application.
type customIcon struct {
	// Match is compared case-insensitively with the entry name, the binary
	// name and the full command; the first match wins.
	Match string `toml:"match"`
	// Path is a PNG, JPEG or SVG file; "~" is expanded.
	Path string `toml:"path"`
}

// themeScrolling controls the mouse wheel and list animation.
type themeScrolling struct {
	// Natural inverts the wheel direction (content follows the wheel, like a
	// touchpad): wheel down moves the list towards the top.
	Natural bool `toml:"natural"`
	// Speed is the number of result rows moved per wheel notch. Fractional
	// values (for example 0.5) give finer scroll steps.
	Speed float64 `toml:"speed"`
	// Smooth animates wheel and keyboard scrolling; false jumps instantly.
	Smooth bool `toml:"smooth"`
}

// defaultConfigTOML is written when the configuration file is missing.
const defaultConfigTOML = `# Tablonch configuration.
#
# Location: $XDG_CONFIG_HOME/tablonch/config.toml
#           (usually ~/.config/tablonch/config.toml)

# Interface language: en, ru, fr, es, de, it, pt, zh, ja, ko.
language = "en"

# Preferred terminal emulator for "!" quick commands (empty = $TERMINAL or auto-detect).
terminal = ""

# Extra directories scanned for executables, in addition to $PATH.
# "~" is expanded to the home directory.
bin_dirs = []

# Entries pinned to the top of the list. Matched case-insensitively against the
# application name, the binary name or a custom entry name.
favorites = []

# ---------------------------------------------------------------------------
# Theming. Every key is optional.
#
# Colors: an empty string means "take this color from the GTK theme"
# (gtk-theme-name from settings.ini). To override one color use any of
#   "#rgb", "#rrggbb", "#rrggbbaa", "rgb(30, 30, 46)", "rgba(30,30,46,0.9)"
# or "gtk" to explicitly fall back to the GTK value.
# If the GTK theme cannot be found, a built-in dark palette is used.
#
# Fonts: sizes are in sp; 0 means "derive from GTK gtk-font-name".
# Indents: in dp. Frames: width/radius in dp.
# ---------------------------------------------------------------------------

[theme.window]
width = 760
height = 560

[theme.colors]
# All empty: inherit from the GTK theme (Breeze-Dark, Adwaita, ...).
background = ""
panel = ""
foreground = ""
accent = ""
accent_text = ""
selection = ""
selection_text = ""
border = ""
border_unfocused = ""
hint = ""
error = ""

[theme.fonts]
family = ""
size = 0
search_family = ""
search_size = 0
title_size = 0
hint_size = 0

[theme.indents]
window = 18
content = 12
search = 14
search_vertical = 10
row = 12
row_vertical = 7

[theme.frames]
enabled = true
search = true
list = true
width = 1
radius = 8

[theme.title]
# Show the header panel and draw a frame around it.
show = true
frame = true
# Custom title string; empty shows the application name ("Tablonch").
text = ""

[theme.hints]
show = true
frame = true
text = ""
search_placeholder = ""

[theme.icons]
enabled = true
# Icon size in dp.
size = 22
# Icon theme used for lookups; empty takes gtk-icon-theme-name from GTK
# (fallback: hicolor). Icons are looked up as PNG/JPEG first, then SVG.
theme = ""

# Custom icons override the theme icon for matching applications. "match" is
# compared case-insensitively with the application name, the binary name and
# the command; the first matching rule wins.
#
# [[theme.icons.custom]]
# match = "Firefox"
# path = "~/Pictures/icons/firefox.png"
#
# [[theme.icons.custom]]
# match = "kitty"
# path = "/usr/share/icons/hicolor/128x128/apps/kitty.png"

[theme.scrolling]
# Natural inverts the mouse wheel direction (touchpad-like).
natural = false
# Rows moved per mouse-wheel notch; fractional values (e.g. 0.5) are allowed.
speed = 1
# Smooth animated scrolling for the wheel and keyboard navigation.
smooth = true

# Manually added entries: they behave like any other launcher entry.
# Uncomment and edit to add your own commands.
#
# [[custom]]
# name = "My tool"
# command = "~/apps/mytool --some-flag"
# keywords = ["mytool", "tool"]
`

// defaultConfig returns the configuration used when the file is missing or
// cannot be parsed.
func defaultConfig() config {
	return config{Language: "en", Theme: defaultThemeConfig()}
}

// defaultThemeConfig is the built-in theme used when the file does not set
// anything. Colors stay empty so they resolve from GTK.
func defaultThemeConfig() themeConfig {
	return themeConfig{
		Window: themeWindow{Width: 760, Height: 560},
		Indents: themeIndents{
			Window:         18,
			Content:        12,
			Search:         14,
			SearchVertical: 10,
			Row:            12,
			RowVertical:    7,
		},
		Frames:    themeFrames{Enabled: true, Search: true, List: true, Width: 1, Radius: 8},
		Title:     themeTitle{Show: true, Frame: true},
		Hints:     themeHints{Show: true, Frame: true},
		Icons:     themeIcons{Enabled: true, Size: 22},
		Scrolling: themeScrolling{Speed: 1, Smooth: true},
	}
}

// configPath resolves the configuration file path: the explicit override (from
// the -config flag) or $XDG_CONFIG_HOME/tablonch/config.toml.
func configPath(override string) (string, error) {
	if override != "" {
		return expandHome(strings.TrimSpace(override)), nil
	}
	if dir := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); dir != "" {
		return filepath.Join(dir, "tablonch", "config.toml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "tablonch", "config.toml"), nil
}

// loadConfig reads the configuration file. A missing file is not an error: the
// default file is created and default values are returned. A parse error is
// returned as a human-readable message together with the defaults, so the
// launcher can still start and show the problem.
func loadConfig(override string) (config, string) {
	path, err := configPath(override)
	if err != nil {
		return defaultConfig(), "cannot resolve the config path: " + err.Error()
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return defaultConfig(), "cannot read " + path + ": " + err.Error()
		}
		if werr := writeDefaultConfig(path); werr != nil {
			return defaultConfig(), "cannot create " + path + ": " + werr.Error()
		}
		return defaultConfig(), ""
	}

	cfg := defaultConfig()
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return defaultConfig(), "config error in " + path + ": " + err.Error()
	}
	cfg.normalize()
	return cfg, ""
}

// writeDefaultConfig creates the configuration file with default content.
func writeDefaultConfig(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// The file may have been created by another instance in the meantime.
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte(defaultConfigTOML), 0o644)
}

// normalize trims values, expands "~" in paths, drops empty entries and
// repairs out-of-range theme values.
func (c *config) normalize() {
	c.Language = strings.ToLower(strings.TrimSpace(c.Language))
	c.Terminal = strings.TrimSpace(c.Terminal)

	dirs := c.BinDirs[:0]
	for _, dir := range c.BinDirs {
		dir = strings.TrimSpace(expandHome(dir))
		if dir != "" {
			dirs = append(dirs, dir)
		}
	}
	c.BinDirs = dirs

	favs := c.Favorites[:0]
	for _, fav := range c.Favorites {
		if fav = strings.TrimSpace(fav); fav != "" {
			favs = append(favs, fav)
		}
	}
	c.Favorites = favs

	custom := c.Custom[:0]
	for _, entry := range c.Custom {
		entry.Name = strings.TrimSpace(entry.Name)
		entry.Command = strings.TrimSpace(entry.Command)
		if entry.Command == "" {
			continue
		}
		if entry.Name == "" {
			entry.Name = entry.Command
		}
		custom = append(custom, entry)
	}
	c.Custom = custom

	c.Theme.normalize()
}

// normalize repairs the theme table: zero values fall back to the built-in
// defaults and out-of-range values are clamped.
func (t *themeConfig) normalize() {
	def := defaultThemeConfig()

	t.Window.Width = clampInt(t.Window.Width, 0, 320, 7680, def.Window.Width)
	t.Window.Height = clampInt(t.Window.Height, 0, 240, 4320, def.Window.Height)

	for _, p := range []*string{
		&t.Colors.Background, &t.Colors.Panel, &t.Colors.Foreground,
		&t.Colors.Accent, &t.Colors.AccentText, &t.Colors.Selection,
		&t.Colors.SelectionText, &t.Colors.Border, &t.Colors.BorderUnfocused,
		&t.Colors.Hint, &t.Colors.Error,
	} {
		*p = strings.TrimSpace(*p)
	}
	t.Fonts.Family = strings.TrimSpace(t.Fonts.Family)
	t.Fonts.SearchFamily = strings.TrimSpace(t.Fonts.SearchFamily)

	t.Fonts.Size = clampInt(t.Fonts.Size, 0, 8, 96, def.Fonts.Size)
	t.Fonts.SearchSize = clampInt(t.Fonts.SearchSize, 0, 8, 96, def.Fonts.SearchSize)
	t.Fonts.TitleSize = clampInt(t.Fonts.TitleSize, 0, 8, 96, def.Fonts.TitleSize)
	t.Fonts.HintSize = clampInt(t.Fonts.HintSize, 0, 6, 96, def.Fonts.HintSize)

	t.Indents.Window = clampBounds(t.Indents.Window, 0, 240)
	t.Indents.Content = clampBounds(t.Indents.Content, 0, 120)
	t.Indents.Search = clampBounds(t.Indents.Search, 0, 120)
	t.Indents.SearchVertical = clampBounds(t.Indents.SearchVertical, 0, 120)
	t.Indents.Row = clampBounds(t.Indents.Row, 0, 120)
	t.Indents.RowVertical = clampBounds(t.Indents.RowVertical, 0, 120)

	t.Frames.Width = clampBounds(t.Frames.Width, 0, 12)
	t.Frames.Radius = clampBounds(t.Frames.Radius, 0, 64)

	t.Title.Text = strings.TrimSpace(t.Title.Text)

	t.Hints.Text = strings.TrimSpace(t.Hints.Text)
	t.Hints.SearchPlaceholder = strings.TrimSpace(t.Hints.SearchPlaceholder)

	t.Icons.Size = clampInt(t.Icons.Size, 0, 12, 96, def.Icons.Size)
	t.Icons.Theme = strings.TrimSpace(t.Icons.Theme)
	custom := t.Icons.Custom[:0]
	for _, ic := range t.Icons.Custom {
		ic.Match = strings.TrimSpace(ic.Match)
		ic.Path = strings.TrimSpace(expandHome(ic.Path))
		if ic.Match == "" || ic.Path == "" {
			continue
		}
		custom = append(custom, ic)
	}
	t.Icons.Custom = custom

	t.Scrolling.Speed = clampFloat(t.Scrolling.Speed, 0, 0.1, 20, def.Scrolling.Speed)
}

// clampFloat: when v is zero, use def; otherwise clamp v into [lo,hi].
func clampFloat(v, zero, lo, hi, def float64) float64 {
	if v == zero {
		return def
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// clampBounds clamps v into [lo,hi] without treating any value as unset.
func clampBounds(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// clampInt: when v is zero, use def; otherwise clamp v into [lo,hi].
func clampInt(v, zero, lo, hi, def int) int {
	if v == zero {
		return def
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// envFirst returns the first non-empty environment variable among names.
// It lets Tablonch accept both its own TABLONCH_* names and the legacy
// GOLAUNCHER_* names inherited from the upstream project.
func envFirst(names ...string) string {
	for _, name := range names {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}

// expandHome replaces a leading "~" with the user home directory.
func expandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, path[2:])
}
