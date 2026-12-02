package main

import (
	"image/color"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// GTK theme resolution.
//
// Tablonch is a GTK-agnostic Gio application, but it can read the current GTK
// theme so the launcher blends into the desktop: settings.ini selects the
// theme, gtk-3.0/gtk.css provides the @define-color palette. Colors that the
// user leaves empty in [theme.colors] are inherited from here.
//
// The parser understands the common GTK CSS subset used by real themes:
//
//	@define-color name #rrggbb;
//	@define-color name rgba(30, 30, 46, 0.85);
//	@define-color alias @name;
//	@define-color faded alpha(@name, 0.6);
//
// A missing theme, unreadable settings or a malformed color never breaks the
// application: the built-in dark palette is used instead and a note is
// reported by -print-theme / the perf report.
// ---------------------------------------------------------------------------

// gtkEnv is the filesystem/environment input of the GTK lookup. It is a value
// type so tests can point it at a temporary HOME.
type gtkEnv struct {
	Home          string
	XDGConfigHome string
	XDGDataHome   string
	XDGDataDirs   string
	GTKTheme      string
}

// currentGTKEnv snapshots the environment the GTK lookup should use.
func currentGTKEnv() gtkEnv {
	home, _ := os.UserHomeDir()
	return gtkEnv{
		Home:          home,
		XDGConfigHome: os.Getenv("XDG_CONFIG_HOME"),
		XDGDataHome:   os.Getenv("XDG_DATA_HOME"),
		XDGDataDirs:   os.Getenv("XDG_DATA_DIRS"),
		GTKTheme:      os.Getenv("GTK_THEME"),
	}
}

// gtkSettings is the subset of GTK settings.ini Tablonch cares about.
type gtkSettings struct {
	ThemeName     string
	IconThemeName string
	FontName      string
	FontFamily    string
	FontPointSize float64
	PreferDark    bool
	SettingsPath  string
}

// gtkTheme is the resolved GTK theme: settings plus parsed @define-color
// entries. Colors is nil when no usable theme was found.
type gtkTheme struct {
	Settings gtkSettings
	CSSPath  string
	Colors   map[string]color.NRGBA
	Dark     bool
	Notes    []string
}

// gtkSettingsPaths lists settings.ini candidates in priority order.
func gtkSettingsPaths(env gtkEnv) []string {
	var paths []string
	if env.XDGConfigHome != "" {
		paths = append(paths, filepath.Join(env.XDGConfigHome, "gtk-3.0", "settings.ini"))
	}
	if env.Home != "" {
		paths = append(paths, filepath.Join(env.Home, ".config", "gtk-3.0", "settings.ini"))
	}
	paths = append(paths, "/etc/gtk-3.0/settings.ini")
	return paths
}

// gtkThemeDirs lists theme directories in GTK's own search order.
func gtkThemeDirs(env gtkEnv) []string {
	var dirs []string
	if env.XDGDataHome != "" {
		dirs = append(dirs, filepath.Join(env.XDGDataHome, "themes"))
	}
	if env.Home != "" {
		dirs = append(dirs, filepath.Join(env.Home, ".themes"))
	}
	dataDirs := env.XDGDataDirs
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, dir := range strings.Split(dataDirs, ":") {
		dir = strings.TrimSpace(dir)
		if dir != "" {
			dirs = append(dirs, filepath.Join(dir, "themes"))
		}
	}
	dirs = append(dirs, "/usr/share/themes")
	return dedupeStrings(dirs)
}

// readGTKSettings parses the first readable settings.ini.
func readGTKSettings(env gtkEnv) (gtkSettings, []string) {
	var notes []string
	for _, path := range gtkSettingsPaths(env) {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		s := parseGTKSettings(string(data))
		s.SettingsPath = path
		if s.ThemeName == "" {
			s.ThemeName = "Adwaita"
		}
		s.FontFamily, s.FontPointSize = parseGTKFontName(s.FontName)
		return s, notes
	}
	// No settings.ini at all: still honour GTK_THEME and assume Adwaita.
	notes = append(notes, "no GTK settings.ini found; assuming Adwaita")
	return gtkSettings{ThemeName: "Adwaita"}, notes
}

// parseGTKSettings extracts key=value pairs from an ini-like file.
func parseGTKSettings(data string) gtkSettings {
	values := parseIni(data)
	s := gtkSettings{
		ThemeName:     values["gtk-theme-name"],
		IconThemeName: values["gtk-icon-theme-name"],
		FontName:      values["gtk-font-name"],
	}
	if v, ok := values["gtk-application-prefer-dark-theme"]; ok && strings.EqualFold(strings.TrimSpace(v), "true") {
		s.PreferDark = true
	}
	return s
}

// parseIni parses a simple key=value file; comments and blank lines are
// ignored, surrounding quotes are stripped.
func parseIni(data string) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "[") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		if key != "" {
			out[key] = value
		}
	}
	return out
}

// parseGTKFontName splits a Pango font description such as "Noto Sans  10" into
// a family and a point size. A missing size returns 0.
func parseGTKFontName(desc string) (family string, size float64) {
	desc = strings.TrimSpace(desc)
	if desc == "" {
		return "", 0
	}
	if m := gtkFontRe.FindStringSubmatch(desc); m != nil {
		size, _ = strconv.ParseFloat(m[2], 64)
		return strings.TrimSpace(m[1]), size
	}
	return desc, 0
}

var gtkFontRe = regexp.MustCompile(`^(.*?)\s+([0-9]+(?:\.[0-9]+)?)$`)

// resolveGTK resolves the GTK theme, its settings and its color palette.
func resolveGTK(env gtkEnv) gtkTheme {
	settings, notes := readGTKSettings(env)
	gt := gtkTheme{Settings: settings, Notes: notes}

	// GTK_THEME=Name or GTK_THEME=Name:dark overrides settings.ini.
	themeName := settings.ThemeName
	darkVariant := false
	if env.GTKTheme != "" {
		name := env.GTKTheme
		if base, variant, ok := strings.Cut(name, ":"); ok {
			name = base
			darkVariant = strings.EqualFold(variant, "dark")
		}
		themeName = name
	}
	gt.Settings.ThemeName = themeName

	candidates := []string{themeName}
	if (settings.PreferDark || darkVariant) && !strings.Contains(strings.ToLower(themeName), "dark") {
		candidates = append(candidates, themeName+"-dark")
	}

	for _, name := range candidates {
		cssPath, ok := findThemeCSS(env, name)
		if !ok {
			continue
		}
		data, err := os.ReadFile(cssPath)
		if err != nil {
			gt.Notes = append(gt.Notes, "cannot read "+cssPath+": "+err.Error())
			continue
		}
		raw := parseCSSDefines(string(data))
		colors := resolveCSSColorMap(raw)
		if len(colors) == 0 {
			gt.Notes = append(gt.Notes, "no @define-color entries in "+cssPath)
			continue
		}
		gt.CSSPath = cssPath
		gt.Colors = colors
		gt.Dark = themeIsDark(name, settings.PreferDark, darkVariant, colors)
		return gt
	}

	gt.Notes = append(gt.Notes, "GTK theme CSS not found for "+themeName+"; using the built-in palette")
	gt.Dark = true
	return gt
}

// findThemeCSS locates name/gtk-3.0/gtk.css in the theme search path.
func findThemeCSS(env gtkEnv, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	for _, dir := range gtkThemeDirs(env) {
		for _, candidate := range []string{
			filepath.Join(dir, name, "gtk-3.0", "gtk.css"),
			filepath.Join(dir, name, "gtk-3.0", "gtk-contained.css"),
			filepath.Join(dir, name, "gtk.css"),
		} {
			if _, err := os.Stat(candidate); err == nil {
				return candidate, true
			}
		}
	}
	return "", false
}

// themeIsDark guesses whether a theme is dark: an explicit "dark" in the name,
// the GTK preference, or a dark theme background.
func themeIsDark(name string, preferDark, darkVariant bool, colors map[string]color.NRGBA) bool {
	if darkVariant || strings.Contains(strings.ToLower(name), "dark") {
		return true
	}
	if c, ok := firstColor(colors, "theme_bg_color", "theme_base_color"); ok {
		return luminance(c) < 0.5
	}
	return preferDark
}

// ---------------------------------------------------------------------------
// GTK CSS @define-color parser
// ---------------------------------------------------------------------------

var cssDefineRe = regexp.MustCompile(`@define-color\s+([A-Za-z0-9_-]+)\s+(.*?);`)

// parseCSSDefines collects raw @define-color declarations, ignoring comments.
func parseCSSDefines(css string) map[string]string {
	css = stripCSSComments(css)
	out := make(map[string]string)
	for _, m := range cssDefineRe.FindAllStringSubmatch(css, -1) {
		out[m[1]] = strings.TrimSpace(m[2])
	}
	return out
}

// stripCSSComments removes /* ... */ and // line comments while leaving string
// contents alone (GTK themes do not use comments inside strings in practice).
func stripCSSComments(css string) string {
	var b strings.Builder
	b.Grow(len(css))
	for i := 0; i < len(css); {
		if strings.HasPrefix(css[i:], "/*") {
			if end := strings.Index(css[i+2:], "*/"); end >= 0 {
				i += 2 + end + 2
				continue
			}
			break
		}
		if strings.HasPrefix(css[i:], "//") {
			if end := strings.IndexByte(css[i:], '\n'); end >= 0 {
				i += end
				continue
			}
			break
		}
		b.WriteByte(css[i])
		i++
	}
	return b.String()
}

// resolveCSSColorMap resolves every raw declaration to a color, following
// @references and alpha() calls. Unresolvable entries are dropped.
func resolveCSSColorMap(raw map[string]string) map[string]color.NRGBA {
	out := make(map[string]color.NRGBA, len(raw))
	for name := range raw {
		resolver := cssResolver{raw: raw, seen: make(map[string]bool)}
		if c, ok := resolver.resolveName(name); ok {
			out[name] = c
		}
	}
	return out
}

type cssResolver struct {
	raw  map[string]string
	seen map[string]bool
}

// resolveName resolves a palette entry by name.
func (r *cssResolver) resolveName(name string) (color.NRGBA, bool) {
	name = strings.TrimSpace(strings.TrimPrefix(name, "@"))
	if r.seen == nil {
		r.seen = make(map[string]bool)
	}
	if name == "" || r.seen[name] {
		return color.NRGBA{}, false
	}
	raw, ok := r.raw[name]
	if !ok {
		// Real themes often define the actual color with a suffix and only an
		// alias with the canonical name; accept a few well-known suffixes.
		for _, suffix := range []string{"_breeze", "_dark", "_light", "-dark", "-light"} {
			if v, ok2 := r.raw[name+suffix]; ok2 {
				raw, ok = v, true
				break
			}
		}
		if !ok {
			return color.NRGBA{}, false
		}
	}
	r.seen[name] = true
	defer delete(r.seen, name)
	return r.resolveValue(raw)
}

// resolveValue resolves a CSS color expression.
func (r *cssResolver) resolveValue(expr string) (color.NRGBA, bool) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return color.NRGBA{}, false
	}
	if strings.HasPrefix(expr, "@") {
		return r.resolveName(expr)
	}
	lower := strings.ToLower(expr)
	if strings.HasPrefix(lower, "alpha(") && strings.HasSuffix(expr, ")") {
		inner := expr[len("alpha(") : len(expr)-1]
		args := splitArgs(inner)
		if len(args) == 2 {
			c, ok := r.resolveValue(args[0])
			if !ok {
				return color.NRGBA{}, false
			}
			f, ok := parseNumber(args[1])
			if !ok {
				return color.NRGBA{}, false
			}
			return scaleAlpha(c, f), true
		}
		return color.NRGBA{}, false
	}
	if strings.HasPrefix(lower, "rgb(") || strings.HasPrefix(lower, "rgba(") {
		inner := expr[strings.IndexByte(expr, '(')+1:]
		inner = strings.TrimSuffix(inner, ")")
		args := splitArgs(inner)
		if len(args) < 3 {
			return color.NRGBA{}, false
		}
		c := color.NRGBA{A: 0xff}
		chans := []*uint8{&c.R, &c.G, &c.B}
		for i := 0; i < 3; i++ {
			v, ok := parseChannel(args[i])
			if !ok {
				return color.NRGBA{}, false
			}
			*chans[i] = v
		}
		if len(args) >= 4 {
			f, ok := parseNumber(args[3])
			if !ok {
				return color.NRGBA{}, false
			}
			if strings.HasPrefix(lower, "rgba(") || f <= 1 {
				c.A = uint8(math.Round(clamp01(f) * 255))
			}
		}
		return c, true
	}
	return parseHexColor(expr)
}

// splitArgs splits a comma separated argument list outside parentheses.
func splitArgs(s string) []string {
	var args []string
	depth := 0
	last := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				args = append(args, strings.TrimSpace(s[last:i]))
				last = i + 1
			}
		}
	}
	if last <= len(s) {
		args = append(args, strings.TrimSpace(s[last:]))
	}
	return args
}

func parseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return 0, false
		}
		return v / 100, true
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

func parseChannel(s string) (uint8, bool) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return 0, false
		}
		return uint8(math.Round(clamp01(v/100) * 255)), true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return uint8(math.Round(clampF(v, 0, 255))), true
}

// parseHexColor parses #rgb, #rgba, #rrggbb and #rrggbbaa.
func parseHexColor(s string) (color.NRGBA, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return color.NRGBA{}, false
	}
	hex := strings.TrimPrefix(s, "#")
	if len(hex) == 3 || len(hex) == 4 {
		var expanded strings.Builder
		for _, r := range hex {
			expanded.WriteRune(r)
			expanded.WriteRune(r)
		}
		hex = expanded.String()
	}
	if len(hex) != 6 && len(hex) != 8 {
		return color.NRGBA{}, false
	}
	values := make([]uint8, 0, 4)
	for i := 0; i < len(hex); i += 2 {
		v, err := strconv.ParseUint(hex[i:i+2], 16, 8)
		if err != nil {
			return color.NRGBA{}, false
		}
		values = append(values, uint8(v))
	}
	c := color.NRGBA{R: values[0], G: values[1], B: values[2], A: 0xff}
	if len(values) == 4 {
		c.A = values[3]
	}
	return c, true
}

// parseConfigColor parses a color from the configuration. The empty string and
// "gtk" report ok=false, meaning "ask GTK".
func parseConfigColor(s string) (color.NRGBA, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "gtk") {
		return color.NRGBA{}, false
	}
	if c, ok := parseHexColor(s); ok {
		return c, true
	}
	r := cssResolver{raw: map[string]string{}}
	if c, ok := r.resolveValue(s); ok {
		return c, true
	}
	return color.NRGBA{}, false
}

// firstColor returns the first defined color among names.
func firstColor(colors map[string]color.NRGBA, names ...string) (color.NRGBA, bool) {
	for _, name := range names {
		if c, ok := colors[name]; ok {
			return c, true
		}
	}
	return color.NRGBA{}, false
}

// ---------------------------------------------------------------------------
// small color helpers shared by the theming code
// ---------------------------------------------------------------------------

func clampF(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
func clamp01(v float64) float64        { return clampF(v, 0, 1) }

func scaleAlpha(c color.NRGBA, f float64) color.NRGBA {
	c.A = uint8(math.Round(clamp01(float64(c.A)/255*f) * 255))
	return c
}

func luminance(c color.NRGBA) float64 {
	toLin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*toLin(c.R) + 0.7152*toLin(c.G) + 0.0722*toLin(c.B)
}

func isDarkColor(c color.NRGBA) bool { return luminance(c) < 0.45 }

// mix blends a and b: t=0 returns a, t=1 returns b.
func mix(a, b color.NRGBA, t float64) color.NRGBA {
	t = clamp01(t)
	lerp := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t))
	}
	return color.NRGBA{R: lerp(a.R, b.R), G: lerp(a.G, b.G), B: lerp(a.B, b.B), A: lerp(a.A, b.A)}
}

// contrastText returns black or white, whichever reads better on bg.
func contrastText(bg color.NRGBA) color.NRGBA {
	if luminance(bg) > 0.35 {
		return color.NRGBA{R: 0x1a, G: 0x1a, B: 0x1a, A: 0xff}
	}
	return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := in[:0]
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
