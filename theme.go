package main

import (
	"fmt"
	"image/color"
	"strings"
)

// ---------------------------------------------------------------------------
// Theme: the resolved colors, fonts, indents, frames and hints used by the GUI.
//
// Every color has three possible sources, in priority order:
//
//  1. an explicit value in [theme.colors] (#hex, rgb(), rgba());
//  2. the current GTK theme palette (settings.ini -> gtk-3.0/gtk.css);
//  3. a built-in dark or light palette derived from (2) when possible.
//
// The resolution is a pure function of the configuration plus the environment,
// which keeps it testable; the GTK part takes ~1 ms with warm caches and the
// expensive part is Gio's text shaper, which is created once.
// ---------------------------------------------------------------------------

// Theme is the fully resolved appearance of the interface.
type Theme struct {
	// Window colors.
	Bg    color.NRGBA
	Panel color.NRGBA

	// Text and accents.
	Fg          color.NRGBA
	Accent      color.NRGBA
	AccentText  color.NRGBA
	Selection   color.NRGBA
	SelectionFg color.NRGBA
	Border      color.NRGBA
	BorderIdle  color.NRGBA
	Hint        color.NRGBA
	Error       color.NRGBA

	Fonts     fontSet
	Indents   indents
	Frames    frames
	Title     titleSettings
	Hints     hints
	Icons     iconsSettings
	Scrolling scrolling

	// Width and Height are the initial window size in dp.
	Width  int
	Height int

	// Dark reports whether the palette is dark (used for small derivations).
	Dark bool
	// Source describes where the colors came from, for -print-theme.
	Source string
	// Notes collects non-fatal resolution problems.
	Notes []string
}

// indents are resolved paddings in dp.
type indents struct {
	Window         int
	Content        int
	Search         int
	SearchVertical int
	Row            int
	RowVertical    int
}

// frames are the resolved frame settings.
type frames struct {
	Enabled bool
	Search  bool
	List    bool
	Width   int
	Radius  int
}

// titleSettings are the resolved header settings.
type titleSettings struct {
	// Show toggles the whole header.
	Show bool
	// Text is the effective title string (never empty).
	Text string
	// Frame draws a frame around the header (subject to frames.Enabled).
	Frame bool
}

// hints are the resolved footer/placeholder settings.
type hints struct {
	Show        bool
	Frame       bool
	Text        string
	Placeholder string
}

// iconsSettings are the resolved icon settings.
type iconsSettings struct {
	Enabled bool
	Size    int
	// Theme is the icon theme used for lookups (never empty).
	Theme string
	// Custom maps application names/binary names/commands to icon files.
	Custom []customIcon
	// Dirs lists the icon theme roots found in the environment.
	Dirs []string
}

// scrolling are the resolved wheel settings.
type scrolling struct {
	Natural bool
	Speed   float64
	Smooth  bool
}

// resolveTheme turns the configuration plus the current environment into a Theme.
func resolveTheme(cfg themeConfig) *Theme {
	return resolveThemeEnv(cfg, currentGTKEnv())
}

// resolveThemeEnv is resolveTheme with an explicit environment, so tests can
// point the GTK lookup at a temporary theme directory.
func resolveThemeEnv(cfg themeConfig, env gtkEnv) *Theme {
	gtk := resolveGTK(env)
	t := &Theme{Dark: gtk.Dark}
	t.Notes = append(t.Notes, gtk.Notes...)

	fallback := fallbackPalette(gtk.Dark)

	// pick: explicit config color > GTK palette entry > zero (derived below).
	pick := func(raw string, names ...string) color.NRGBA {
		if c, ok := parseConfigColor(raw); ok {
			return c
		}
		if c, ok := firstColor(gtk.Colors, names...); ok {
			return c
		}
		return color.NRGBA{}
	}
	defined := func(c color.NRGBA) bool { return c.A != 0 }

	t.Bg = pick(cfg.Colors.Background, "theme_bg_color")
	if !defined(t.Bg) {
		t.Bg = fallback.bg
	}
	gtkPanel := pick(cfg.Colors.Panel, "theme_base_color")
	if defined(gtkPanel) {
		t.Panel = gtkPanel
	} else {
		t.Panel = mix(t.Bg, fallback.fg, 0.05)
	}

	t.Fg = pick(cfg.Colors.Foreground, "theme_fg_color", "theme_text_color")
	if !defined(t.Fg) {
		t.Fg = fallback.fg
	}
	// Guard against an unusable theme: text must contrast with the background.
	if contrastRatio(t.Fg, t.Bg) < 3 {
		t.Fg = contrastText(t.Bg)
		t.Notes = append(t.Notes, "foreground had too little contrast; switched to the contrasting color")
	}

	t.Accent = pick(cfg.Colors.Accent, "theme_selected_bg_color", "accent_color")
	if !defined(t.Accent) {
		t.Accent = fallback.accent
	}
	t.Selection = pick(cfg.Colors.Selection, "theme_selected_bg_color")
	if !defined(t.Selection) {
		t.Selection = t.Accent
	}
	t.AccentText = pick(cfg.Colors.AccentText, "theme_selected_fg_color")
	if !defined(t.AccentText) {
		t.AccentText = contrastText(t.Accent)
	}
	t.SelectionFg = pick(cfg.Colors.SelectionText, "theme_selected_fg_color")
	if !defined(t.SelectionFg) {
		t.SelectionFg = contrastText(t.Selection)
	}
	// A selection color equal to the background would make the active row
	// invisible; blend towards the accent instead.
	if contrastRatio(t.Selection, t.Panel) < 1.15 {
		t.Selection = mix(t.Panel, t.Accent, 0.45)
		t.SelectionFg = contrastText(t.Selection)
		t.Notes = append(t.Notes, "selection color did not stand out; derived one from the accent")
	}

	t.Border = pick(cfg.Colors.Border, "borders", "theme_borders_color")
	if !defined(t.Border) {
		t.Border = mix(t.Bg, t.Fg, 0.22)
	}
	t.BorderIdle = pick(cfg.Colors.BorderUnfocused, "unfocused_borders", "borders")
	if !defined(t.BorderIdle) {
		t.BorderIdle = mix(t.Bg, t.Fg, 0.12)
	}
	t.Hint = pick(cfg.Colors.Hint, "insensitive_fg_color", "theme_unfocused_fg_color")
	if !defined(t.Hint) {
		t.Hint = mix(t.Fg, t.Bg, 0.42)
	}
	t.Error = pick(cfg.Colors.Error, "error_color", "theme_error_color")
	if !defined(t.Error) {
		t.Error = fallback.error
	}

	switch {
	case gtk.Colors != nil && gtk.CSSPath != "":
		t.Source = fmt.Sprintf("GTK theme %s (%s)", gtk.Settings.ThemeName, gtk.CSSPath)
	case gtk.Colors != nil:
		t.Source = "GTK theme " + gtk.Settings.ThemeName
	default:
		if gtk.Dark {
			t.Source = "built-in dark palette (GTK theme not found)"
		} else {
			t.Source = "built-in light palette (GTK theme not found)"
		}
	}

	t.Fonts = loadFontSet(cfg.Fonts, gtk)
	t.Notes = append(t.Notes, t.Fonts.Notes...)

	t.Indents = indents{
		Window:         cfg.Indents.Window,
		Content:        cfg.Indents.Content,
		Search:         cfg.Indents.Search,
		SearchVertical: cfg.Indents.SearchVertical,
		Row:            cfg.Indents.Row,
		RowVertical:    cfg.Indents.RowVertical,
	}
	t.Frames = frames{
		Enabled: cfg.Frames.Enabled,
		Search:  cfg.Frames.Enabled && cfg.Frames.Search,
		List:    cfg.Frames.Enabled && cfg.Frames.List,
		Width:   cfg.Frames.Width,
		Radius:  cfg.Frames.Radius,
	}
	titleText := cfg.Title.Text
	if titleText == "" {
		titleText = appName
	}
	// The frames master switch also turns off the per-element title and
	// hints frames; their own switches only narrow it down further.
	t.Title = titleSettings{
		Show:  cfg.Title.Show,
		Text:  titleText,
		Frame: cfg.Frames.Enabled && cfg.Title.Frame,
	}
	t.Hints = hints{
		Show:        cfg.Hints.Show,
		Frame:       cfg.Frames.Enabled && cfg.Hints.Frame,
		Text:        cfg.Hints.Text,
		Placeholder: cfg.Hints.SearchPlaceholder,
	}
	iconTheme := cfg.Icons.Theme
	if iconTheme == "" {
		iconTheme = gtk.Settings.IconThemeName
	}
	if iconTheme == "" {
		iconTheme = "hicolor"
	}
	t.Icons = iconsSettings{
		Enabled: cfg.Icons.Enabled,
		Size:    cfg.Icons.Size,
		Theme:   iconTheme,
		Custom:  cfg.Icons.Custom,
		Dirs:    iconThemeRoots(env),
	}
	t.Scrolling = scrolling{Natural: cfg.Scrolling.Natural, Speed: cfg.Scrolling.Speed, Smooth: cfg.Scrolling.Smooth}
	t.Width = cfg.Window.Width
	t.Height = cfg.Window.Height
	return t
}

// palette is the built-in fallback palette.
type palette struct {
	bg, panel, fg, accent, accentText, border, borderIdle, hint, error color.NRGBA
}

// fallbackPalette returns the built-in dark or light palette.
func fallbackPalette(dark bool) palette {
	if !dark {
		return palette{
			bg:         hex(0xf4, 0xf5, 0xf7),
			panel:      hex(0xff, 0xff, 0xff),
			fg:         hex(0x1d, 0x20, 0x24),
			accent:     hex(0x1c, 0x71, 0xd8),
			accentText: hex(0xff, 0xff, 0xff),
			border:     hex(0xc4, 0xc9, 0xcf),
			borderIdle: hex(0xdf, 0xe3, 0xe8),
			hint:       hex(0x6b, 0x72, 0x78),
			error:      hex(0xc0, 0x1c, 0x28),
		}
	}
	return palette{
		bg:         hex(0x1b, 0x1e, 0x22),
		panel:      hex(0x15, 0x18, 0x1c),
		fg:         hex(0xee, 0xf1, 0xf4),
		accent:     hex(0x3d, 0xae, 0xe9),
		accentText: hex(0xff, 0xff, 0xff),
		border:     hex(0x3a, 0x40, 0x46),
		borderIdle: hex(0x2a, 0x2f, 0x34),
		hint:       hex(0x9a, 0xa2, 0xaa),
		error:      hex(0xff, 0x6b, 0x6b),
	}
}

func hex(r, g, b uint8) color.NRGBA { return color.NRGBA{R: r, G: g, B: b, A: 0xff} }

// contrastRatio is the WCAG contrast ratio between two colors.
func contrastRatio(a, b color.NRGBA) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// rowHover is the background of the row under the mouse pointer.
func (t *Theme) rowHover() color.NRGBA {
	if t.Dark {
		return mix(t.Panel, t.Fg, 0.09)
	}
	return mix(t.Panel, t.Fg, 0.05)
}

// searchHint returns the placeholder shown in the empty search field.
func (t *Theme) searchHint(m messages) string {
	if t.Hints.Placeholder != "" {
		return t.Hints.Placeholder
	}
	hint := strings.TrimRight(strings.TrimSpace(m.Search), ": ")
	if hint == "" {
		hint = "Search"
	}
	return hint + "…"
}

// footerHint returns the keyboard hint shown at the bottom.
func (t *Theme) footerHint(m messages) string {
	if !t.Hints.Show {
		return ""
	}
	if t.Hints.Text != "" {
		return t.Hints.Text
	}
	return m.Hint
}
