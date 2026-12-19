package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"gioui.org/unit"
)

// ---------------------------------------------------------------------------
// Font loading.
//
// Gio's text shaper needs an explicit font collection: unlike a browser it does
// not silently fall back to a system font when a family is missing. Tablonch
// therefore resolves the configured (or GTK) font family to real font files via
// fontconfig (fc-match), parses them with opentype and always appends the
// embedded Go fonts as a glyph fallback. If fontconfig is unavailable the
// built-in Go fonts are used and the UI stays readable.
// ---------------------------------------------------------------------------

// fontSet is the resolved typography of the application.
type fontSet struct {
	Shaper       *text.Shaper
	Family       string
	SearchFamily string

	Size       unit.Sp
	SearchSize unit.Sp
	TitleSize  unit.Sp
	HintSize   unit.Sp

	// Faces is the number of parsed font faces in the collection (debug/perf).
	Faces int
	Notes []string
}

// fontSpec is a font family plus the styles Tablonch needs.
type fontSpec struct {
	family string
	// sources maps a (weight, style) pair to a font file path.
	regular string
	bold    string
}

// fcMatchFunc resolves a fontconfig pattern to a file path.
type fcMatchFunc func(pattern string) (string, error)

// loadFontSet builds the text shaper and the sizes for the UI.
//
// Defaults: the family comes from [theme.fonts].family, then from GTK's
// gtk-font-name, then "sans". Sizes derive from the GTK point size (1pt ~ 1.33sp
// at 96 dpi); without GTK 15sp body / 17sp search / 21sp title / 13sp hint.
func loadFontSet(cfg themeFonts, gtk gtkTheme) fontSet {
	fs := fontSet{Notes: append([]string(nil), gtk.Notes...)}

	family := strings.TrimSpace(cfg.Family)
	if family == "" {
		family = strings.TrimSpace(gtk.Settings.FontFamily)
	}
	if family == "" {
		family = "sans"
	}
	fs.Family = family

	baseSize := cfg.Size
	if baseSize <= 0 {
		if gtk.Settings.FontPointSize > 0 {
			baseSize = int(gtk.Settings.FontPointSize*4/3 + 0.5)
			if baseSize < 10 {
				baseSize = 10
			}
		} else {
			baseSize = 15
		}
	}
	fs.Size = unit.Sp(baseSize)

	fs.SearchFamily = strings.TrimSpace(cfg.SearchFamily)
	if fs.SearchFamily == "" {
		fs.SearchFamily = family
	}
	fs.SearchSize = unit.Sp(cfg.SearchSize)
	if fs.SearchSize <= 0 {
		fs.SearchSize = fs.Size + 2
	}
	fs.TitleSize = unit.Sp(cfg.TitleSize)
	if fs.TitleSize <= 0 {
		fs.TitleSize = fs.Size + 6
	}
	fs.HintSize = unit.Sp(cfg.HintSize)
	if fs.HintSize <= 0 {
		fs.HintSize = fs.Size - 2
		if fs.HintSize < 9 {
			fs.HintSize = 9
		}
	}

	match := fcMatch
	faces, notes := buildFontFaces(family, fs.SearchFamily, match)
	fs.Faces = len(faces)
	fs.Notes = append(fs.Notes, notes...)
	fs.Shaper = text.NewShaper(text.WithCollection(faces))
	return fs
}

// buildFontFaces loads regular+bold faces for the UI and search families and
// appends the embedded Go fonts as a fallback. It never returns an empty
// collection.
func buildFontFaces(uiFamily, searchFamily string, match fcMatchFunc) ([]font.FontFace, []string) {
	families := []string{uiFamily}
	if searchFamily != "" && !strings.EqualFold(searchFamily, uiFamily) {
		families = append(families, searchFamily)
	}

	type resolved struct {
		family string
		spec   fontSpec
		notes  []string
	}
	results := make([]resolved, len(families))

	if len(families) == 1 {
		var specNotes []string
		results[0] = resolved{
			family: families[0],
			spec:   resolveFontSpec(families[0], match, &specNotes),
			notes:  specNotes,
		}
	} else {
		// Different UI and search families: query fontconfig concurrently, the
		// fc-match processes dominate startup time. Each goroutine writes to
		// its own result slot; parsing and the shared slices stay sequential.
		var wg sync.WaitGroup
		for i, family := range families {
			i, family := i, family
			wg.Add(1)
			go func() {
				defer wg.Done()
				var specNotes []string
				spec := resolveFontSpec(family, match, &specNotes)
				results[i] = resolved{family: family, spec: spec, notes: specNotes}
			}()
		}
		wg.Wait()
	}

	var notes []string
	var faces []font.FontFace
	parsed := make(map[string]font.Face)

	for _, res := range results {
		notes = append(notes, res.notes...)
		for _, style := range []struct {
			path   string
			weight font.Weight
		}{
			{res.spec.regular, font.Normal},
			{res.spec.bold, font.Bold},
		} {
			if style.path == "" {
				continue
			}
			face, ok := parsed[style.path]
			if !ok {
				data, err := os.ReadFile(style.path)
				if err != nil {
					notes = append(notes, fmt.Sprintf("cannot read font %s: %v", style.path, err))
					continue
				}
				f, err := opentype.Parse(data)
				if err != nil {
					notes = append(notes, fmt.Sprintf("cannot parse font %s: %v", style.path, err))
					continue
				}
				parsed[style.path] = f
				face = f
			}
			faces = append(faces, font.FontFace{
				Font: font.Font{Typeface: font.Typeface(res.family), Weight: style.weight},
				Face: face,
			})
		}
	}

	// The embedded Go regular font: always last, so missing glyphs (Cyrillic,
	// Greek, arrows) are covered even when the system family lacks them. Only
	// the regular face is added — parsing the whole gofont collection costs
	// ~30 ms of startup time and the extras (italic/mono/smallcaps) are never
	// requested by the interface.
	fallback := gofont.Regular()
	faces = append(faces, fallback...)
	if len(faces) == len(fallback) {
		notes = append(notes, "no system font loaded; using the embedded Go fonts")
	}
	return faces, notes
}

// resolveFontSpec finds the regular and bold files of a family.
func resolveFontSpec(family string, match fcMatchFunc, notes *[]string) fontSpec {
	family = strings.TrimSpace(family)
	if family == "" {
		family = "sans"
	}
	spec := fontSpec{family: family}

	// Regular and bold are resolved concurrently: fc-match is a subprocess and
	// two sequential calls cost ~20 ms each on a cold cache.
	type found struct {
		path string
		note string
	}
	find := func(style string) found {
		pattern := family
		if style != "" {
			pattern += ":style=" + style
		}
		out, err := match(pattern)
		if err != nil || strings.TrimSpace(out) == "" {
			if err != nil {
				return found{note: fmt.Sprintf("fontconfig cannot resolve %q: %v", family, err)}
			}
			return found{}
		}
		path := strings.TrimSpace(strings.Split(out, "\n")[0])
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			return found{note: fmt.Sprintf("fontconfig returned a missing file for %q: %s", family, path)}
		}
		return found{path: path}
	}

	var regular, bold found
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); regular = find("Regular") }()
	go func() { defer wg.Done(); bold = find("Bold") }()
	wg.Wait()
	for _, f := range []found{regular, bold} {
		if f.note != "" {
			*notes = append(*notes, f.note)
		}
	}
	spec.regular = regular.path
	spec.bold = bold.path
	if spec.bold == "" {
		spec.bold = spec.regular
	}
	if spec.regular == "" {
		// Last resort: scan the standard font directories for a file whose name
		// starts with the family. Works in containers without fontconfig.
		if path := findFontFileByName(family); path != "" {
			spec.regular = path
			spec.bold = path
			*notes = append(*notes, fmt.Sprintf("fontconfig missed %q; using %s", family, path))
		}
	}
	return spec
}

// fcMatch asks fontconfig for the best matching font file.
func fcMatch(pattern string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "fc-match", "-f", "%{file}", pattern).Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// fontDirs are the standard font directories scanned as a fallback.
func fontDirs() []string {
	var dirs []string
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".fonts"), filepath.Join(home, ".local", "share", "fonts"))
	}
	dirs = append(dirs, "/usr/share/fonts", "/usr/local/share/fonts", "/usr/share/fonts/truetype", "/usr/share/fonts/opentype")
	return dirs
}

// findFontFileByName searches the font directories for a file whose base name
// starts with the family name (letters and digits only, case-insensitive).
func findFontFileByName(family string) string {
	want := sanitizeFontName(family)
	if want == "" {
		return ""
	}
	var found string
	budget := 20000
	for _, dir := range fontDirs() {
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if budget--; budget <= 0 {
				return filepath.SkipAll
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".ttf" && ext != ".otf" && ext != ".ttc" {
				return nil
			}
			base := sanitizeFontName(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
			if strings.HasPrefix(base, want) {
				found = path
				return filepath.SkipAll
			}
			return nil
		})
		if found != "" {
			return found
		}
	}
	return ""
}

// sanitizeFontName lowercases and drops everything but letters and digits.
func sanitizeFontName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}
