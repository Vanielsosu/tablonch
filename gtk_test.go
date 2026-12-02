package main

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func TestParseIni(t *testing.T) {
	data := `
# comment
; another comment
[Settings]
gtk-theme-name = "Breeze-Dark"
gtk-font-name=Cantarell 11
empty=
no_equals_line
`
	got := parseIni(data)
	want := map[string]string{
		"gtk-theme-name": "Breeze-Dark",
		"gtk-font-name":  "Cantarell 11",
		"empty":          "",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("parseIni[%q] = %q, want %q", k, got[k], v)
		}
	}
}

func TestParseGTKSettings(t *testing.T) {
	s := parseGTKSettings(`
[Settings]
gtk-theme-name=adw-gtk3-dark
gtk-application-prefer-dark-theme=true
gtk-font-name=Adwaita Sans 10.5
`)
	if s.ThemeName != "adw-gtk3-dark" {
		t.Errorf("ThemeName = %q", s.ThemeName)
	}
	if !s.PreferDark {
		t.Error("PreferDark should be true")
	}
	if s.FontName != "Adwaita Sans 10.5" {
		t.Errorf("FontName = %q", s.FontName)
	}
}

func TestParseGTKFontName(t *testing.T) {
	cases := []struct {
		in         string
		wantFamily string
		wantSize   float64
	}{
		{"Noto Sans  10", "Noto Sans", 10},
		{"Adwaita Sans 10.5", "Adwaita Sans", 10.5},
		{"Cantarell", "Cantarell", 0},
		{"", "", 0},
	}
	for _, c := range cases {
		family, size := parseGTKFontName(c.in)
		if family != c.wantFamily || size != c.wantSize {
			t.Errorf("parseGTKFontName(%q) = (%q,%v), want (%q,%v)", c.in, family, size, c.wantFamily, c.wantSize)
		}
	}
}

func TestReadGTKSettingsFromTempHome(t *testing.T) {
	root := t.TempDir()
	cfgHome := filepath.Join(root, "config")
	dir := filepath.Join(cfgHome, "gtk-3.0")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "[Settings]\ngtk-theme-name=TestTheme\ngtk-font-name=Adwaita Sans 12\n"
	if err := os.WriteFile(filepath.Join(dir, "settings.ini"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s, notes := readGTKSettings(gtkEnv{XDGConfigHome: cfgHome})
	if s.ThemeName != "TestTheme" || s.FontFamily != "Adwaita Sans" || s.FontPointSize != 12 {
		t.Fatalf("settings = %+v (notes %v)", s, notes)
	}
	if len(notes) != 0 {
		t.Errorf("unexpected notes: %v", notes)
	}

	// No settings.ini at all: Adwaita is assumed and a note is reported.
	s, notes = readGTKSettings(gtkEnv{Home: filepath.Join(root, "empty-home")})
	if s.ThemeName != "Adwaita" {
		t.Errorf("ThemeName = %q, want Adwaita", s.ThemeName)
	}
	if len(notes) == 0 {
		t.Error("expected a note about the missing settings.ini")
	}
}

func TestParseCSSDefines(t *testing.T) {
	raw := parseCSSDefines(`
/* @define-color skip_me #000000; */
@define-color theme_bg_color #202326;
@define-color theme_fg_color @theme_fg_color_breeze;
@define-color theme_fg_color_breeze #fcfcfc;
@define-color faded alpha(@theme_selected_bg_color, 0.5);
@define-color theme_selected_bg_color rgb(61, 174, 233);
	`)
	for _, name := range []string{"theme_bg_color", "theme_fg_color", "theme_fg_color_breeze", "faded", "theme_selected_bg_color"} {
		if _, ok := raw[name]; !ok {
			t.Errorf("missing @define-color %s (got %v)", name, raw)
		}
	}
	if _, ok := raw["skip_me"]; ok {
		t.Error("commented out @define-color must be ignored")
	}
}

func TestStripCSSComments(t *testing.T) {
	in := "a /* b */ c // d\ne"
	got := stripCSSComments(in)
	if got != "a  c \ne" {
		t.Fatalf("stripCSSComments = %q", got)
	}
}

func TestResolveCSSColorMap(t *testing.T) {
	raw := parseCSSDefines(`
@define-color theme_bg_color_breeze #202326;
@define-color theme_bg_color @theme_bg_color_breeze;
@define-color theme_fg_color #fcfcfc;
@define-color selected alpha(@theme_bg_color, 0.5);
@define-color mixed rgb(10%, 50%, 100%);
@define-color broken not-a-color;
@define-color theme_selected_bg_color @missing;
`)
	colors := resolveCSSColorMap(raw)

	if got := colors["theme_bg_color"]; got != (color.NRGBA{R: 0x20, G: 0x23, B: 0x26, A: 0xff}) {
		t.Errorf("theme_bg_color = %+v, want alias resolved to #202326", got)
	}
	if got := colors["theme_bg_color_breeze"]; got != (color.NRGBA{R: 0x20, G: 0x23, B: 0x26, A: 0xff}) {
		t.Errorf("theme_bg_color_breeze = %+v", got)
	}
	if got := colors["selected"]; got.A != 128 || got.R != 0x20 {
		t.Errorf("alpha() = %+v, want color with half alpha", got)
	}
	if got := colors["mixed"]; got.R != 26 || got.G != 128 || got.B != 255 {
		t.Errorf("rgb percentages = %+v", got)
	}
	if _, ok := colors["broken"]; ok {
		t.Error("invalid color must be dropped")
	}
	if _, ok := colors["theme_selected_bg_color"]; ok {
		t.Error("unresolvable alias must be dropped")
	}

	// The canonical name may be missing while only the suffixed variant exists.
	if c, ok := firstColor(colors, "theme_bg_color"); !ok || c.A == 0 {
		t.Error("firstColor should find the canonical alias")
	}
	suffixed := resolveCSSColorMap(parseCSSDefines(`@define-color accent_color_dark #112233;`))
	r := cssResolver{raw: map[string]string{"accent_color_dark": "#112233"}}
	c, ok := r.resolveName("accent_color")
	if !ok || c != hex(0x11, 0x22, 0x33) {
		t.Errorf("suffix fallback = %+v ok=%v (map %v)", c, ok, suffixed)
	}
}

func TestThemeIsDark(t *testing.T) {
	dark := map[string]color.NRGBA{"theme_bg_color": hex(0x1b, 0x1e, 0x22)}
	light := map[string]color.NRGBA{"theme_bg_color": hex(0xf4, 0xf5, 0xf7)}
	if !themeIsDark("Adwaita", false, false, dark) {
		t.Error("dark background should be detected as dark")
	}
	if themeIsDark("Adwaita", false, false, light) {
		t.Error("light background should not be detected as dark")
	}
	if themeIsDark("Adwaita", true, false, light) {
		t.Error("an explicit light palette should win over prefer-dark, because the palette is the ground truth")
	}
	if !themeIsDark("Breeze-Dark", false, false, light) {
		t.Error("theme name with 'dark' should be dark")
	}
}

func TestGTKThemeDirsOrder(t *testing.T) {
	dirs := gtkThemeDirs(gtkEnv{
		Home:        "/home/u",
		XDGDataHome: "/home/u/.local/share",
		XDGDataDirs: "/usr/local/share:/usr/share",
	})
	if len(dirs) < 4 {
		t.Fatalf("theme dirs = %v", dirs)
	}
	if dirs[0] != "/home/u/.local/share/themes" {
		t.Errorf("first theme dir = %q", dirs[0])
	}
	seen := map[string]bool{}
	for _, d := range dirs {
		if seen[d] {
			t.Errorf("duplicate theme dir %q", d)
		}
		seen[d] = true
	}
}

func TestResolveGTKMissingThemeNote(t *testing.T) {
	gt := resolveGTK(gtkEnv{
		Home:        "/nonexistent-home-for-tablonch",
		XDGDataHome: "/nonexistent-data-for-tablonch",
		XDGDataDirs: "/nonexistent-share-for-tablonch",
	})
	if gt.CSSPath != "" {
		t.Errorf("CSSPath = %q, want empty", gt.CSSPath)
	}
	if len(gt.Colors) != 0 {
		t.Errorf("colors = %v, want none", gt.Colors)
	}
	if len(gt.Notes) == 0 {
		t.Error("expected a note explaining the missing theme")
	}
}
