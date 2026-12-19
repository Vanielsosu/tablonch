package main

import (
	"errors"
	"strings"
	"testing"

	"gioui.org/font/gofont"
)

func TestLoadFontSetDefaults(t *testing.T) {
	fs := loadFontSet(themeFonts{}, gtkTheme{})
	if fs.Shaper == nil {
		t.Fatal("shaper must not be nil")
	}
	if fs.Family != "sans" {
		t.Errorf("Family = %q, want sans", fs.Family)
	}
	if fs.Size != 15 || fs.SearchSize != 17 || fs.TitleSize != 21 || fs.HintSize != 13 {
		t.Errorf("sizes = %v/%v/%v/%v, want 15/17/21/13",
			fs.Size, fs.SearchSize, fs.TitleSize, fs.HintSize)
	}
	if fs.Faces < len(gofont.Regular()) {
		t.Errorf("Faces = %d, want at least the embedded Go font", fs.Faces)
	}
}

func TestLoadFontSetFromGTKPointSize(t *testing.T) {
	gt := gtkTheme{Settings: gtkSettings{ThemeName: "Test", FontFamily: "Adwaita Sans", FontPointSize: 10.5}}
	fs := loadFontSet(themeFonts{}, gt)
	if fs.Family != "Adwaita Sans" {
		t.Errorf("Family = %q, want Adwaita Sans from GTK", fs.Family)
	}
	// 10.5pt at 96dpi ~= 14sp
	if fs.Size != 14 {
		t.Errorf("Size = %v, want 14 (derived from the GTK point size)", fs.Size)
	}
	if fs.SearchSize != fs.Size+2 || fs.TitleSize != fs.Size+6 {
		t.Errorf("derived sizes = %v/%v", fs.SearchSize, fs.TitleSize)
	}
}

func TestLoadFontSetConfigOverrides(t *testing.T) {
	gt := gtkTheme{Settings: gtkSettings{ThemeName: "Test", FontFamily: "Adwaita Sans", FontPointSize: 9}}
	cfg := themeFonts{
		Family:       "Adwaita Mono",
		SearchFamily: "Adwaita Sans",
		Size:         20,
		SearchSize:   22,
		TitleSize:    26,
		HintSize:     15,
	}
	fs := loadFontSet(cfg, gt)
	if fs.Family != "Adwaita Mono" || fs.SearchFamily != "Adwaita Sans" {
		t.Errorf("families = %q/%q", fs.Family, fs.SearchFamily)
	}
	if fs.Size != 20 || fs.SearchSize != 22 || fs.TitleSize != 26 || fs.HintSize != 15 {
		t.Errorf("sizes = %v/%v/%v/%v", fs.Size, fs.SearchSize, fs.TitleSize, fs.HintSize)
	}
}

func TestBuildFontFacesWithoutFontconfig(t *testing.T) {
	// Simulate a container without fontconfig: nothing resolves, so only the
	// embedded Go fonts remain, and the UI stays readable.
	match := func(string) (string, error) { return "", errors.New("fc-match: executable not found") }
	faces, notes := buildFontFaces("sans", "sans", match)
	if len(faces) != len(gofont.Regular()) {
		t.Fatalf("faces = %d, want only the embedded Go font (%d)", len(faces), len(gofont.Regular()))
	}
	if !notesContain(notes, "no system font") {
		t.Errorf("notes = %v, want a fallback note", notes)
	}
}

func TestBuildFontFacesDedupesSearchFamily(t *testing.T) {
	// A matcher that resolves everything to one real font file.
	path, err := fcMatch("sans")
	if err != nil || path == "" {
		t.Skip("fontconfig is not available in this environment")
	}
	path = strings.TrimSpace(strings.Split(path, "\n")[0])
	match := func(string) (string, error) { return path, nil }
	faces, _ := buildFontFaces("sans", "Sans", match)
	if len(faces) != len(gofont.Regular())+2 {
		t.Fatalf("faces = %d, want regular+bold plus embedded fallback (%d)", len(faces), len(gofont.Regular())+2)
	}
}

// TestBuildFontFacesDifferentFamiliesConcurrent runs buildFontFaces with two
// distinct families that both resolve to a real font file, so the parsing and
// append phases race unless they are serialized. Run with -race.
func TestBuildFontFacesDifferentFamiliesConcurrent(t *testing.T) {
	path, err := fcMatch("sans")
	if err != nil || path == "" {
		t.Skip("fontconfig is not available in this environment")
	}
	path = strings.TrimSpace(strings.Split(path, "\n")[0])
	match := func(string) (string, error) { return path, nil }
	faces, _ := buildFontFaces("FamilyA", "FamilyB", match)
	if len(faces) != len(gofont.Regular())+4 {
		t.Fatalf("faces = %d, want regular+bold for both families plus embedded fallback (%d)",
			len(faces), len(gofont.Regular())+4)
	}
	got := map[string]int{}
	for _, f := range faces {
		got[string(f.Font.Typeface)]++
	}
	if got["FamilyA"] != 2 || got["FamilyB"] != 2 {
		t.Errorf("typefaces = %v, want 2 faces for each family", got)
	}
}

func TestBuildFontFacesMissingFile(t *testing.T) {
	match := func(string) (string, error) { return "/nonexistent/font.ttf", nil }
	faces, notes := buildFontFaces("sans", "sans", match)
	if len(faces) != len(gofont.Regular()) {
		t.Fatalf("faces = %d, want the embedded fallback only", len(faces))
	}
	if !notesContain(notes, "missing file") {
		t.Errorf("notes = %v, want a missing-file note", notes)
	}
}

func TestResolveFontSpecFallsBackToScan(t *testing.T) {
	match := func(string) (string, error) { return "", errors.New("no fontconfig") }
	var notes []string
	spec := resolveFontSpec("Adwaita Sans", match, &notes)
	if spec.regular == "" {
		t.Skip("no Adwaita Sans file installed to fall back to")
	}
	if !notesContain(notes, "fontconfig missed") {
		t.Errorf("notes = %v, want a scan-fallback note", notes)
	}
}

func TestSanitizeFontName(t *testing.T) {
	cases := map[string]string{
		"Adwaita Sans":    "adwaitasans",
		"NimbusSans-Bold": "nimbussansbold",
		"Noto Sans CJK":   "notosanscjk",
		"!!!":             "",
	}
	for in, want := range cases {
		if got := sanitizeFontName(in); got != want {
			t.Errorf("sanitizeFontName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFCMatch(t *testing.T) {
	out, err := fcMatch("sans")
	if err != nil {
		t.Skip("fc-match not available")
	}
	if strings.TrimSpace(out) == "" {
		t.Error("fc-match returned no font file")
	}
}
