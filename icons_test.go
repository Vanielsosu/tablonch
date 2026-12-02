package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTestPNG writes a solid-color PNG and returns its path.
func writeTestPNG(t *testing.T, path string, w, h int, c color.NRGBA) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode: %v", err)
	}
	return path
}

// writeTestFile writes a small text file (SVG) and returns its path.
func writeTestFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

func testIconEnv(t *testing.T) (gtkEnv, string) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	dataHome := filepath.Join(root, "datahome")
	dataDir := filepath.Join(root, "datadir")
	env := gtkEnv{
		Home:        home,
		XDGDataHome: dataHome,
		XDGDataDirs: dataDir,
	}
	return env, root
}

func TestIconThemeRootsOrder(t *testing.T) {
	env, root := testIconEnv(t)
	roots := iconThemeRoots(env)
	if len(roots) == 0 {
		t.Fatal("no icon theme roots")
	}
	want := []string{
		filepath.Join(root, "datahome", "icons"),
		filepath.Join(root, "home", ".local", "share", "icons"),
		filepath.Join(root, "home", ".icons"),
		filepath.Join(root, "datadir", "icons"),
	}
	for i, w := range want {
		if roots[i] != w {
			t.Fatalf("root[%d] = %q, want %q (all: %v)", i, roots[i], w, roots)
		}
	}
	// Duplicates must be removed.
	seen := map[string]bool{}
	for _, r := range roots {
		if seen[r] {
			t.Errorf("duplicate root %q", r)
		}
		seen[r] = true
	}
}

func TestIconThemeNames(t *testing.T) {
	names := iconThemeNames("breeze-dark")
	if names[0] != "breeze-dark" || names[1] != "hicolor" {
		t.Fatalf("names = %v, want configured theme first then hicolor", names)
	}
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			t.Errorf("duplicate theme %q", n)
		}
		seen[n] = true
	}
	if got := iconThemeNames(""); got[0] != "hicolor" {
		t.Errorf("empty theme should start with hicolor, got %v", got)
	}
}

func TestIconSizeDirsNearest(t *testing.T) {
	dirs := iconSizeDirs(22)
	if dirs[0] != "22x22" || dirs[1] != "22" {
		t.Fatalf("smallest distance first = %v", dirs[:2])
	}
	dirs = iconSizeDirs(30)
	// 32 is closer than 24, and the larger size wins the tie against itself.
	if dirs[0] != "32x32" || dirs[1] != "32" {
		t.Fatalf("nearest to 30 = %v", dirs[:2])
	}
}

func TestResolveIconFileFindsThemeIcon(t *testing.T) {
	env, root := testIconEnv(t)
	roots := iconThemeRoots(env)
	want := writeTestPNG(t, filepath.Join(root, "datahome", "icons", "TestTheme", "48x48", "apps", "foo.png"), 4, 4, color.NRGBA{R: 0xff, A: 0xff})
	if got := resolveIconFile("foo", "TestTheme", roots, 22); got != want {
		t.Fatalf("resolveIconFile = %q, want %q", got, want)
	}
}

func TestResolveIconFilePrefersNearestSize(t *testing.T) {
	env, root := testIconEnv(t)
	roots := iconThemeRoots(env)
	base := filepath.Join(root, "datahome", "icons", "TestTheme")
	writeTestPNG(t, filepath.Join(base, "16x16", "apps", "foo.png"), 2, 2, color.NRGBA{R: 0xff, A: 0xff})
	want := writeTestPNG(t, filepath.Join(base, "64x64", "apps", "foo.png"), 2, 2, color.NRGBA{R: 0xff, A: 0xff})
	if got := resolveIconFile("foo", "TestTheme", roots, 64); got != want {
		t.Fatalf("resolveIconFile = %q, want the 64px icon %q", got, want)
	}
	// A smaller request should pick the smaller icon.
	small := filepath.Join(base, "16x16", "apps", "foo.png")
	if got := resolveIconFile("foo", "TestTheme", roots, 16); got != small {
		t.Fatalf("resolveIconFile = %q, want the 16px icon %q", got, small)
	}
}

func TestResolveIconFileScalableAndHicolorFallback(t *testing.T) {
	env, root := testIconEnv(t)
	roots := iconThemeRoots(env)
	want := writeTestPNG(t, filepath.Join(root, "datadir", "icons", "hicolor", "scalable", "apps", "bar.png"), 2, 2, color.NRGBA{G: 0xff, A: 0xff})
	// The configured theme does not exist; hicolor must be used.
	if got := resolveIconFile("bar", "MissingTheme", roots, 24); got != want {
		t.Fatalf("resolveIconFile = %q, want %q", got, want)
	}
}

func TestResolveIconFilePixmapsFallback(t *testing.T) {
	env, root := testIconEnv(t)
	roots := iconThemeRoots(env)
	want := writeTestPNG(t, filepath.Join(root, "datadir", "pixmaps", "loose.png"), 2, 2, color.NRGBA{B: 0xff, A: 0xff})
	if got := resolveIconFile("loose", "hicolor", roots, 24); got != want {
		t.Fatalf("resolveIconFile = %q, want %q", got, want)
	}
}

func TestResolveIconFileAbsoluteAndMissing(t *testing.T) {
	env, root := testIconEnv(t)
	roots := iconThemeRoots(env)
	abs := writeTestPNG(t, filepath.Join(root, "custom.png"), 2, 2, color.NRGBA{R: 0xff, A: 0xff})
	if got := resolveIconFile(abs, "hicolor", roots, 24); got != abs {
		t.Fatalf("absolute path = %q, want %q", got, abs)
	}
	if got := resolveIconFile(filepath.Join(root, "nope.png"), "hicolor", roots, 24); got != "" {
		t.Fatalf("missing absolute path = %q, want empty", got)
	}
	if got := resolveIconFile("does-not-exist", "hicolor", roots, 24); got != "" {
		t.Fatalf("missing theme icon = %q, want empty", got)
	}
	if got := resolveIconFile("", "hicolor", roots, 24); got != "" {
		t.Fatalf("empty name = %q, want empty", got)
	}
}

func TestResolveIconFileExplicitExtension(t *testing.T) {
	env, root := testIconEnv(t)
	roots := iconThemeRoots(env)
	want := writeTestPNG(t, filepath.Join(root, "datahome", "icons", "TestTheme", "48x48", "apps", "baz.png"), 2, 2, color.NRGBA{R: 0xff, A: 0xff})
	if got := resolveIconFile("baz.png", "TestTheme", roots, 48); got != want {
		t.Fatalf("resolveIconFile = %q, want %q", got, want)
	}
}

func TestCustomIconPathMatching(t *testing.T) {
	custom := []customIcon{
		{Match: "Firefox", Path: "~/icons/firefox.png"},
		{Match: "firefox-bin", Path: "/tmp/bin.png"},
		{Match: "/usr/bin/mycmd --flag", Path: "/tmp/cmd.png"},
		{Match: "  ", Path: "/tmp/nope.png"},
	}
	home, _ := os.UserHomeDir()

	e := Entry{Name: "Firefox", Exec: "firefox %u"}
	if got, want := customIconPath(custom, e), filepath.Join(home, "icons", "firefox.png"); got != want {
		t.Fatalf("name match = %q, want %q", got, want)
	}
	e = Entry{Name: "Firefox Browser", Exec: "/usr/lib/firefox/firefox-bin"}
	if got := customIconPath(custom, e); got != "/tmp/bin.png" {
		t.Fatalf("binary match = %q, want /tmp/bin.png", got)
	}
	e = Entry{Name: "Custom", Exec: "/usr/bin/mycmd --flag"}
	if got := customIconPath(custom, e); got != "/tmp/cmd.png" {
		t.Fatalf("command match = %q, want /tmp/cmd.png", got)
	}
	if got := customIconPath(custom, Entry{Name: "Other", Exec: "other"}); got != "" {
		t.Fatalf("non-matching entry = %q, want empty", got)
	}
	if got := customIconPath(nil, Entry{Name: "Firefox"}); got != "" {
		t.Fatalf("no rules = %q, want empty", got)
	}
}

func TestIconSourcePrecedence(t *testing.T) {
	custom := []customIcon{{Match: "Firefox", Path: "/tmp/custom.png"}}
	e := Entry{Name: "Firefox", Icon: "firefox"}
	if got, ok := iconSource(e, custom); !ok || got != "/tmp/custom.png" {
		t.Fatalf("iconSource = %q,%v; custom icon should win", got, ok)
	}
	e = Entry{Name: "Other", Icon: "spotify"}
	if got, ok := iconSource(e, nil); !ok || got != "spotify" {
		t.Fatalf("iconSource = %q,%v", got, ok)
	}
	if _, ok := iconSource(Entry{Name: "No icon"}, nil); ok {
		t.Fatal("entry without Icon should report ok=false")
	}
}

func TestLoadIconFileScalesPNG(t *testing.T) {
	path := writeTestPNG(t, filepath.Join(t.TempDir(), "icon.png"), 8, 8, color.NRGBA{R: 0x20, G: 0x80, B: 0x40, A: 0xff})
	img, err := loadIconFile(path, 16)
	if err != nil {
		t.Fatalf("loadIconFile: %v", err)
	}
	if img.w != 16 || img.h != 16 {
		t.Fatalf("icon size = %dx%d, want 16x16", img.w, img.h)
	}
	// A 2:1 source image must be letterboxed, not stretched.
	path = writeTestPNG(t, filepath.Join(t.TempDir(), "wide.png"), 20, 10, color.NRGBA{R: 0xff, A: 0xff})
	img, err = loadIconFile(path, 16)
	if err != nil {
		t.Fatalf("loadIconFile wide: %v", err)
	}
	if img.w != 16 || img.h != 16 {
		t.Fatalf("wide icon canvas = %dx%d, want 16x16", img.w, img.h)
	}
}

func TestLoadIconFileSVG(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10" fill="#ff0000"/></svg>`
	path := writeTestFile(t, filepath.Join(t.TempDir(), "icon.svg"), svg)
	img, err := loadIconFile(path, 24)
	if err != nil {
		t.Fatalf("loadIconFile svg: %v", err)
	}
	if img.w != 24 || img.h != 24 {
		t.Fatalf("svg icon size = %dx%d, want 24x24", img.w, img.h)
	}
}

func TestDecodeSVGIconPixels(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" fill="#00ff00"/></svg>`
	img, err := decodeSVGIcon([]byte(svg), 16)
	if err != nil {
		t.Fatalf("decodeSVGIcon: %v", err)
	}
	b := img.Bounds()
	if b.Dx() != 16 || b.Dy() != 16 {
		t.Fatalf("bounds = %v, want 16x16", b)
	}
	r, g, bb, a := img.At(8, 8).RGBA()
	if g == 0 || r != 0 || bb != 0 || a == 0 {
		t.Fatalf("center pixel = %d,%d,%d,%d, want green", r, g, bb, a)
	}
}

func TestLoadIconFileErrors(t *testing.T) {
	if _, err := loadIconFile(filepath.Join(t.TempDir(), "missing.png"), 16); err == nil {
		t.Fatal("missing file should fail")
	}
	bad := writeTestFile(t, filepath.Join(t.TempDir(), "bad.png"), "not an image")
	if _, err := loadIconFile(bad, 16); err == nil {
		t.Fatal("invalid image should fail")
	}
}

func TestIconCache(t *testing.T) {
	c := newIconCache()
	k := iconKey{name: "foo", px: 22}
	if !c.begin(k) {
		t.Fatal("first begin should succeed")
	}
	if c.begin(k) {
		t.Fatal("second begin while loading should fail")
	}
	if _, ok := c.get(k); ok {
		t.Fatal("get before finish should miss")
	}
	img := &iconImage{w: 22, h: 22}
	c.finish(k, img, nil)
	if got, ok := c.get(k); !ok || got != img {
		t.Fatal("get after finish should return the image")
	}
	if c.begin(k) {
		t.Fatal("cached icon must not be reloaded")
	}

	// Failed loads are remembered as missing and not retried.
	bad := iconKey{name: "missing", px: 22}
	if !c.begin(bad) {
		t.Fatal("begin missing icon")
	}
	c.finish(bad, nil, os.ErrNotExist)
	if c.begin(bad) {
		t.Fatal("failed icon must not be retried every frame")
	}
	if _, ok := c.get(bad); ok {
		t.Fatal("missing icon must not be in the cache")
	}
}

func TestIconThemeFromGTK(t *testing.T) {
	env, root := testIconEnv(t)
	settings := filepath.Join(root, "home", ".config", "gtk-3.0", "settings.ini")
	writeTestFile(t, settings, "[Settings]\ngtk-theme-name=TestTheme\ngtk-icon-theme-name=Papirus\n")
	gtk := resolveGTK(env)
	if gtk.Settings.IconThemeName != "Papirus" {
		t.Fatalf("icon theme = %q, want Papirus", gtk.Settings.IconThemeName)
	}
	cfg := defaultThemeConfig()
	th := resolveThemeEnv(cfg, env)
	if th.Icons.Theme != "Papirus" {
		t.Fatalf("resolved icon theme = %q, want Papirus", th.Icons.Theme)
	}
	if !strings.HasSuffix(th.Title.Text, appName) {
		t.Fatalf("default title text = %q, want %q", th.Title.Text, appName)
	}
}
