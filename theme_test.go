package main

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseConfigColorFormats(t *testing.T) {
	cases := []struct {
		in     string
		want   color.NRGBA
		wantOK bool
	}{
		{in: "#fff", want: color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, wantOK: true},
		{in: "#3daee9", want: color.NRGBA{R: 0x3d, G: 0xae, B: 0xe9, A: 0xff}, wantOK: true},
		{in: "  #11223380 ", want: color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0x80}, wantOK: true},
		{in: "#abcd", want: color.NRGBA{R: 0xaa, G: 0xbb, B: 0xcc, A: 0xdd}, wantOK: true},
		{in: "rgb(30, 30, 46)", want: color.NRGBA{R: 30, G: 30, B: 46, A: 0xff}, wantOK: true},
		{in: "rgba(30,30,46,0.5)", want: color.NRGBA{R: 30, G: 30, B: 46, A: 128}, wantOK: true},
		{in: "rgb(100%, 0%, 50%)", want: color.NRGBA{R: 255, G: 0, B: 128, A: 0xff}, wantOK: true},
		{in: "", wantOK: false},
		{in: "gtk", wantOK: false},
		{in: "GTK", wantOK: false},
		{in: "red", wantOK: false},
		{in: "#12345", wantOK: false},
	}
	for _, c := range cases {
		got, ok := parseConfigColor(c.in)
		if ok != c.wantOK {
			t.Errorf("parseConfigColor(%q) ok = %v, want %v", c.in, ok, c.wantOK)
			continue
		}
		if ok && got != c.want {
			t.Errorf("parseConfigColor(%q) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

// testGTKEnv builds a temporary GTK environment with a settings.ini and a
// theme CSS file, so the theming tests never depend on the host desktop.
func testGTKEnv(t testing.TB, settings, css string) gtkEnv {
	t.Helper()
	root := t.TempDir()
	configHome := filepath.Join(root, "config")
	dataHome := filepath.Join(root, "data")
	themeDir := filepath.Join(dataHome, "themes", "TestTheme", "gtk-3.0")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(configHome, "gtk-3.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "gtk-3.0", "settings.ini"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "gtk.css"), []byte(css), 0o644); err != nil {
		t.Fatal(err)
	}
	return gtkEnv{
		Home:          filepath.Join(root, "home"),
		XDGConfigHome: configHome,
		XDGDataHome:   dataHome,
		XDGDataDirs:   filepath.Join(root, "share"),
	}
}

const testGTKSettings = `
[Settings]
gtk-theme-name=TestTheme
gtk-application-prefer-dark-theme=true
gtk-font-name=Adwaita Sans 11
`

const testGTKCSS = `
/* @define-color commented_out #000000; */
@define-color theme_bg_color #202020;
@define-color theme_base_color #181818;
@define-color theme_fg_color #f0f0f0;
@define-color theme_selected_bg_color #00aa66;
@define-color theme_selected_fg_color #ffffff;
@define-color borders #404040;
@define-color unfocused_borders #303030;
@define-color insensitive_fg_color rgba(200, 200, 200, 0.5);
@define-color error_color #ff5500;
`

func TestResolveThemeInheritsGTKColors(t *testing.T) {
	env := testGTKEnv(t, testGTKSettings, testGTKCSS)
	cfg := defaultThemeConfig()
	th := resolveThemeEnv(cfg, env)

	cases := []struct {
		name string
		got  color.NRGBA
		want color.NRGBA
	}{
		{"Bg", th.Bg, hex(0x20, 0x20, 0x20)},
		{"Panel", th.Panel, hex(0x18, 0x18, 0x18)},
		{"Fg", th.Fg, hex(0xf0, 0xf0, 0xf0)},
		{"Accent", th.Accent, hex(0x00, 0xaa, 0x66)},
		{"Selection", th.Selection, hex(0x00, 0xaa, 0x66)},
		{"SelectionFg", th.SelectionFg, hex(0xff, 0xff, 0xff)},
		{"Border", th.Border, hex(0x40, 0x40, 0x40)},
		{"BorderIdle", th.BorderIdle, hex(0x30, 0x30, 0x30)},
		{"Error", th.Error, hex(0xff, 0x55, 0x00)},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %+v, want %+v (GTK value)", c.name, c.got, c.want)
		}
	}
	if th.Hint.R != 200 || th.Hint.G != 200 || th.Hint.B != 200 {
		t.Errorf("Hint = %+v, want RGB 200,200,200", th.Hint)
	}
	if !th.Dark {
		t.Error("theme with dark GTK background should be dark")
	}
	if !strings.Contains(th.Source, "TestTheme") {
		t.Errorf("Source = %q, want mention of TestTheme", th.Source)
	}
	if th.Fonts.Family == "" {
		t.Error("font family should be resolved from GTK gtk-font-name")
	}
}

func TestResolveThemeConfigOverridesGTK(t *testing.T) {
	env := testGTKEnv(t, testGTKSettings, testGTKCSS)
	cfg := defaultThemeConfig()
	cfg.Colors.Background = "#101020"
	cfg.Colors.Foreground = "#abcdef"
	cfg.Colors.Selection = "#ff0000"
	cfg.Colors.SelectionText = "#001122"
	th := resolveThemeEnv(cfg, env)

	if th.Bg != hex(0x10, 0x10, 0x20) {
		t.Errorf("Bg = %+v, want configured #101020", th.Bg)
	}
	if th.Fg != hex(0xab, 0xcd, 0xef) {
		t.Errorf("Fg = %+v, want configured #abcdef", th.Fg)
	}
	if th.Selection != hex(0xff, 0x00, 0x00) {
		t.Errorf("Selection = %+v, want configured #ff0000", th.Selection)
	}
	if th.SelectionFg != hex(0x00, 0x11, 0x22) {
		t.Errorf("SelectionFg = %+v, want configured #001122", th.SelectionFg)
	}
	// Unset entries must still come from GTK.
	if th.Panel != hex(0x18, 0x18, 0x18) {
		t.Errorf("Panel = %+v, want inherited GTK #181818", th.Panel)
	}
	if th.Accent != hex(0x00, 0xaa, 0x66) {
		t.Errorf("Accent = %+v, want inherited GTK #00aa66", th.Accent)
	}
}

func TestResolveThemeFallsBackWhenGTKMissing(t *testing.T) {
	root := t.TempDir()
	env := gtkEnv{
		Home:          filepath.Join(root, "home"),
		XDGConfigHome: filepath.Join(root, "config"),
		XDGDataHome:   filepath.Join(root, "data"),
		XDGDataDirs:   filepath.Join(root, "share"),
	}
	th := resolveThemeEnv(defaultThemeConfig(), env)
	for name, c := range map[string]color.NRGBA{
		"Bg": th.Bg, "Panel": th.Panel, "Fg": th.Fg, "Accent": th.Accent,
		"Selection": th.Selection, "Border": th.Border, "Hint": th.Hint, "Error": th.Error,
	} {
		if c.A != 0xff {
			t.Errorf("%s = %+v, want an opaque fallback color", name, c)
		}
	}
	if contrastRatio(th.Fg, th.Bg) < 3 {
		t.Error("fallback palette must keep text readable")
	}
	if th.Source == "" || !strings.Contains(th.Source, "built-in") {
		t.Errorf("Source = %q, want built-in palette note", th.Source)
	}
}

func TestResolveThemeRepairsContrast(t *testing.T) {
	env := testGTKEnv(t, testGTKSettings, testGTKCSS)
	cfg := defaultThemeConfig()
	cfg.Colors.Background = "#000000"
	cfg.Colors.Foreground = "#010101"
	th := resolveThemeEnv(cfg, env)
	if contrastRatio(th.Fg, th.Bg) < 3 {
		t.Errorf("foreground %+v on %+v has too little contrast", th.Fg, th.Bg)
	}
	if !notesContain(th.Notes, "contrast") {
		t.Errorf("expected a contrast note, got %v", th.Notes)
	}
}

func TestResolveThemeDerivesVisibleSelection(t *testing.T) {
	env := testGTKEnv(t, testGTKSettings, testGTKCSS)
	cfg := defaultThemeConfig()
	cfg.Colors.Selection = "#181818" // same as the GTK theme_base_color
	th := resolveThemeEnv(cfg, env)
	if contrastRatio(th.Selection, th.Panel) < 1.15 {
		t.Errorf("selection %+v is invisible on panel %+v", th.Selection, th.Panel)
	}
	if !notesContain(th.Notes, "selection") {
		t.Errorf("expected a selection note, got %v", th.Notes)
	}
}

func TestResolveThemeIndentsFramesHints(t *testing.T) {
	env := testGTKEnv(t, testGTKSettings, testGTKCSS)
	cfg := defaultThemeConfig()
	cfg.Indents = themeIndents{Window: 30, Content: 9, Search: 22, SearchVertical: 11, Row: 18, RowVertical: 5}
	cfg.Frames = themeFrames{Enabled: true, Search: true, List: false, Width: 2, Radius: 12}
	cfg.Title = themeTitle{Show: true, Frame: false, Text: "My Launcher"}
	cfg.Hints = themeHints{Show: true, Frame: true, Text: "custom hint", SearchPlaceholder: "Type here…"}
	cfg.Window = themeWindow{Width: 900, Height: 600}
	th := resolveThemeEnv(cfg, env)

	if th.Indents.Search != 22 || th.Indents.SearchVertical != 11 || th.Indents.RowVertical != 5 {
		t.Errorf("indents not applied: %+v", th.Indents)
	}
	if !th.Frames.Search || th.Frames.List || th.Frames.Width != 2 || th.Frames.Radius != 12 {
		t.Errorf("frames not applied: %+v", th.Frames)
	}
	if !th.Title.Show || th.Title.Frame || th.Title.Text != "My Launcher" {
		t.Errorf("title not applied: %+v", th.Title)
	}
	if !th.Hints.Frame {
		t.Errorf("hints frame not applied: %+v", th.Hints)
	}
	if th.Width != 900 || th.Height != 600 {
		t.Errorf("window size = %dx%d, want 900x600", th.Width, th.Height)
	}

	msg := messagesFor("ru")
	if got := th.searchHint(msg); got != "Type here…" {
		t.Errorf("searchHint = %q, want config placeholder", got)
	}
	if got := th.footerHint(msg); got != "custom hint" {
		t.Errorf("footerHint = %q, want config hint text", got)
	}

	th.Hints.Show = false
	if got := th.footerHint(msg); got != "" {
		t.Errorf("footerHint with hints disabled = %q, want empty", got)
	}
	th.Hints.Show = true
	th.Hints.Text = ""
	hint := th.footerHint(msg)
	if hint == "" {
		t.Error("footerHint should fall back to the localized hint")
	}
}

func TestThemeConfigNormalizeClamps(t *testing.T) {
	cfg := config{Theme: themeConfig{
		Window:  themeWindow{Width: 100000, Height: 10},
		Fonts:   themeFonts{Size: 500, SearchSize: 1},
		Indents: themeIndents{Window: 9999, Content: -5, Search: 9999},
		Frames:  themeFrames{Width: 99, Radius: 999},
	}}
	cfg.normalize()
	if cfg.Theme.Window.Width != 7680 {
		t.Errorf("window width = %d, want clamped 7680", cfg.Theme.Window.Width)
	}
	if cfg.Theme.Window.Height != 240 {
		t.Errorf("window height = %d, want clamped 240", cfg.Theme.Window.Height)
	}
	if cfg.Theme.Indents.Window != 240 || cfg.Theme.Indents.Search != 120 {
		t.Errorf("indents = %+v, want clamped to 240/120", cfg.Theme.Indents)
	}
	if cfg.Theme.Indents.Content != 0 {
		t.Errorf("negative indent = %d, want 0", cfg.Theme.Indents.Content)
	}
	if cfg.Theme.Fonts.Size != 96 || cfg.Theme.Fonts.SearchSize != 8 {
		t.Errorf("font sizes = %+v, want clamped 96/8", cfg.Theme.Fonts)
	}
	if cfg.Theme.Frames.Width != 12 || cfg.Theme.Frames.Radius != 64 {
		t.Errorf("frames = %+v, want clamped width 12 radius 64", cfg.Theme.Frames)
	}
	if cfg.Theme.Window.Width == 0 || cfg.Theme.Indents.Window == 0 {
		t.Error("zero values should fall back to the defaults")
	}
}

func TestConfigParsesThemeTable(t *testing.T) {
	dir := t.TempDir()
	path := writeConfig(t, dir, `
language = "de"

[theme.colors]
background = "#101418"
foreground = "#f5f5f5"
accent = "gtk"
selection = "rgb(255, 140, 0)"

[theme.fonts]
family = "Adwaita Sans"
search_family = "Adwaita Mono"
size = 17
search_size = 19
title_size = 24
hint_size = 13

[theme.window]
width = 900
height = 620

[theme.indents]
window = 26
content = 16
search = 34
search_vertical = 14
row = 20
row_vertical = 9

[theme.frames]
enabled = true
search = false
list = true
width = 2
radius = 14

[theme.title]
show = true
frame = false
text = "Moje menu"

[theme.hints]
show = false
frame = true
text = "↑ ↓ выбрать · Enter запустить"
search_placeholder = "Что запустить?"

[theme.icons]
enabled = false
size = 30
theme = "Papirus"

[[theme.icons.custom]]
match = "Firefox"
path = "~/icons/firefox.png"

[theme.scrolling]
natural = true
speed = 5
smooth = false
`)
	cfg, errMsg := loadConfig(path)
	if errMsg != "" {
		t.Fatalf("loadConfig: %s", errMsg)
	}
	if cfg.Theme.Colors.Background != "#101418" {
		t.Errorf("background = %q", cfg.Theme.Colors.Background)
	}
	if cfg.Theme.Colors.Accent != "gtk" {
		t.Errorf("accent = %q, want gtk kept as the inherit marker", cfg.Theme.Colors.Accent)
	}
	if got := cfg.Theme.Colors.Selection; got != "rgb(255, 140, 0)" {
		t.Errorf("selection = %q", got)
	}
	if cfg.Theme.Fonts.Family != "Adwaita Sans" || cfg.Theme.Fonts.SearchSize != 19 || cfg.Theme.Fonts.TitleSize != 24 {
		t.Errorf("fonts = %+v", cfg.Theme.Fonts)
	}
	if cfg.Theme.Window.Width != 900 || cfg.Theme.Window.Height != 620 {
		t.Errorf("window = %+v", cfg.Theme.Window)
	}
	if cfg.Theme.Indents.Search != 34 || cfg.Theme.Indents.SearchVertical != 14 {
		t.Errorf("indents = %+v", cfg.Theme.Indents)
	}
	if cfg.Theme.Frames.Search || !cfg.Theme.Frames.List || cfg.Theme.Frames.Radius != 14 || cfg.Theme.Frames.Width != 2 {
		t.Errorf("frames = %+v", cfg.Theme.Frames)
	}
	if cfg.Theme.Hints.Show || !cfg.Theme.Hints.Frame || cfg.Theme.Hints.Text == "" || cfg.Theme.Hints.SearchPlaceholder == "" {
		t.Errorf("hints = %+v", cfg.Theme.Hints)
	}
	if cfg.Theme.Title.Show != true || cfg.Theme.Title.Frame != false || cfg.Theme.Title.Text != "Moje menu" {
		t.Errorf("title = %+v", cfg.Theme.Title)
	}
	if cfg.Theme.Icons.Enabled || cfg.Theme.Icons.Size != 30 || cfg.Theme.Icons.Theme != "Papirus" || len(cfg.Theme.Icons.Custom) != 1 {
		t.Errorf("icons = %+v", cfg.Theme.Icons)
	}
	if cfg.Theme.Icons.Custom[0].Match != "Firefox" || !strings.HasSuffix(cfg.Theme.Icons.Custom[0].Path, "icons/firefox.png") {
		t.Errorf("custom icon = %+v", cfg.Theme.Icons.Custom[0])
	}
	if !cfg.Theme.Scrolling.Natural || cfg.Theme.Scrolling.Speed != 5 || cfg.Theme.Scrolling.Smooth {
		t.Errorf("scrolling = %+v", cfg.Theme.Scrolling)
	}
}

func TestDefaultConfigDocumentsTheme(t *testing.T) {
	if !strings.Contains(defaultConfigTOML, "[theme.colors]") ||
		!strings.Contains(defaultConfigTOML, "[theme.indents]") ||
		!strings.Contains(defaultConfigTOML, "[theme.frames]") ||
		!strings.Contains(defaultConfigTOML, "[theme.title]") ||
		!strings.Contains(defaultConfigTOML, "[theme.hints]") ||
		!strings.Contains(defaultConfigTOML, "[theme.icons]") ||
		!strings.Contains(defaultConfigTOML, "[theme.scrolling]") ||
		!strings.Contains(defaultConfigTOML, "[theme.fonts]") {
		t.Fatal("the generated config must document every [theme.*] table")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "tablonch", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeDefaultConfig(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "theme_bg_color") && !strings.Contains(string(data), "GTK") {
		t.Error("default config should explain the GTK color inheritance")
	}
}

func notesContain(notes []string, substr string) bool {
	for _, note := range notes {
		if strings.Contains(strings.ToLower(note), strings.ToLower(substr)) {
			return true
		}
	}
	return false
}

func TestDefaultThemeNewDefaults(t *testing.T) {
	cfg := defaultThemeConfig()
	if !cfg.Title.Show || !cfg.Title.Frame || cfg.Title.Text != "" {
		t.Errorf("default title = %+v, want shown with a frame and no custom text", cfg.Title)
	}
	if !cfg.Hints.Show || !cfg.Hints.Frame {
		t.Errorf("default hints = %+v, want shown with a frame", cfg.Hints)
	}
	if !cfg.Icons.Enabled || cfg.Icons.Size != 22 || cfg.Icons.Theme != "" {
		t.Errorf("default icons = %+v, want enabled at 22 dp", cfg.Icons)
	}
	if cfg.Scrolling.Natural || cfg.Scrolling.Speed != 1 || !cfg.Scrolling.Smooth {
		t.Errorf("default scrolling = %+v, want linear, smooth, 1 row per notch", cfg.Scrolling)
	}
	for _, key := range []string{"[theme.title]", "[theme.icons]", "[[theme.icons.custom]]", "[theme.scrolling]", "natural =", "frame =", "size = 22", "speed =", "smooth ="} {
		if !strings.Contains(defaultConfigTOML, key) {
			t.Errorf("default config is missing %q", key)
		}
	}
}

func TestThemeNormalizeNewFields(t *testing.T) {
	cfg := defaultThemeConfig()
	cfg.Title.Text = "  Tablonch  "
	cfg.Icons.Size = 999
	cfg.Icons.Theme = "  Papirus  "
	cfg.Icons.Custom = []customIcon{
		{Match: "  Firefox  ", Path: "  ~/icons/firefox.png  "},
		{Match: "", Path: "/nope.png"},
		{Match: "Empty", Path: "  "},
	}
	cfg.Scrolling.Speed = 99
	cfg.normalize()

	if cfg.Title.Text != "Tablonch" {
		t.Errorf("title text = %q, want trimmed", cfg.Title.Text)
	}
	if cfg.Icons.Size != 96 {
		t.Errorf("icon size = %d, want clamped to 96", cfg.Icons.Size)
	}
	if cfg.Icons.Theme != "Papirus" {
		t.Errorf("icon theme = %q, want trimmed", cfg.Icons.Theme)
	}
	if len(cfg.Icons.Custom) != 1 {
		t.Fatalf("custom icons = %+v, want the empty-match and empty-path rules dropped", cfg.Icons.Custom)
	}
	if cfg.Icons.Custom[0].Match != "Firefox" || !strings.HasSuffix(cfg.Icons.Custom[0].Path, filepath.Join("icons", "firefox.png")) {
		t.Errorf("custom icon = %+v, want trimmed/expanded", cfg.Icons.Custom[0])
	}
	if cfg.Scrolling.Speed != 20 {
		t.Errorf("scroll speed = %v, want clamped to 20", cfg.Scrolling.Speed)
	}

	// Fractional speeds are accepted and clamped at the lower bound.
	cfg = defaultThemeConfig()
	cfg.Scrolling.Speed = 0.25
	cfg.normalize()
	if cfg.Scrolling.Speed != 0.25 {
		t.Errorf("fractional scroll speed = %v, want 0.25", cfg.Scrolling.Speed)
	}
	cfg.Scrolling.Speed = 0.01
	cfg.normalize()
	if cfg.Scrolling.Speed != 0.1 {
		t.Errorf("tiny scroll speed = %v, want clamped to 0.1", cfg.Scrolling.Speed)
	}

	// Zero values fall back to the defaults.
	cfg = defaultThemeConfig()
	cfg.Icons.Size = 0
	cfg.Scrolling.Speed = 0
	cfg.normalize()
	if cfg.Icons.Size != 22 || cfg.Scrolling.Speed != 1 {
		t.Errorf("zero values not defaulted: icons %d speed %v", cfg.Icons.Size, cfg.Scrolling.Speed)
	}
}

func TestFramesMasterSwitchDisablesTitleAndHintsFrames(t *testing.T) {
	cfg := defaultThemeConfig()
	cfg.Frames.Enabled = false
	// Element switches stay on in the configuration, but the master switch
	// must win when the theme is resolved.
	cfg.Title.Frame = true
	cfg.Hints.Frame = true
	// Search and list frames default to on; the master switch must turn them
	// off as well.
	if !cfg.Frames.Search || !cfg.Frames.List {
		t.Fatalf("test setup: default frames should enable search and list frames: %+v", cfg.Frames)
	}
	th := resolveThemeEnv(cfg, gtkEnv{})
	if th.Title.Frame {
		t.Error("title frame is on although frames.enabled is false")
	}
	if th.Hints.Frame {
		t.Error("hints frame is on although frames.enabled is false")
	}
	if th.Frames.Search {
		t.Error("search frame is on although frames.enabled is false")
	}
	if th.Frames.List {
		t.Error("list frame is on although frames.enabled is false")
	}
	if !th.Title.Show || !th.Hints.Show {
		t.Error("the master frame switch must not hide the title or hints panels")
	}

	cfg.Frames.Enabled = true
	th = resolveThemeEnv(cfg, gtkEnv{})
	if !th.Title.Frame || !th.Hints.Frame {
		t.Error("title/hints frames should be drawn when the element switches are on")
	}
	if !th.Frames.Search || !th.Frames.List {
		t.Error("search/list frames should be drawn when frames.enabled is true")
	}
}
