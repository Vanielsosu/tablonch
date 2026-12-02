package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"gioui.org/op/paint"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	xdraw "golang.org/x/image/draw"

	_ "image/jpeg" // register the JPEG decoder for theme icons
)

// ---------------------------------------------------------------------------
// Application icons.
//
// The icon of a .desktop entry is an icon name ("firefox") or an absolute
// path. Names are resolved through the icon theme the desktop uses (GTK's
// gtk-icon-theme-name), falling back to hicolor and to the handful of themes
// that are installed almost everywhere. Both PNG/JPEG and SVG files are
// supported; SVGs are rasterized at the requested pixel size.
//
// Decoding happens off the UI thread: the layout asks the cache for an image,
// and a miss schedules a goroutine that decodes and rescales the file, then
// wakes the window. Until the image is ready the row shows a monogram
// placeholder, so the first frame never waits for disk or SVG rasterization.
// ---------------------------------------------------------------------------

// iconKey identifies one loaded icon: the source (icon name or file path) and
// the requested pixel size.
type iconKey struct {
	name string
	px   int
}

// iconImage is a decoded, already scaled icon that can be painted on any frame.
type iconImage struct {
	op paint.ImageOp
	// w and h are the image dimensions in pixels.
	w, h int
}

// iconCache keeps decoded icons and the in-flight/missing bookkeeping. It is
// safe for concurrent use: the UI thread reads, loader goroutines write.
type iconCache struct {
	mu      sync.Mutex
	images  map[iconKey]*iconImage
	loading map[iconKey]bool
	missing map[iconKey]bool
}

func newIconCache() *iconCache {
	return &iconCache{
		images:  make(map[iconKey]*iconImage),
		loading: make(map[iconKey]bool),
		missing: make(map[iconKey]bool),
	}
}

// get returns a decoded icon, if available.
func (c *iconCache) get(k iconKey) (*iconImage, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	img, ok := c.images[k]
	return img, ok
}

// begin marks the key as loading. It returns true when the caller is
// responsible for the load; false when the icon is already cached, already
// being loaded or known to be missing.
func (c *iconCache) begin(k iconKey) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.images[k]; ok {
		return false
	}
	if c.loading[k] || c.missing[k] {
		return false
	}
	c.loading[k] = true
	return true
}

// finish stores the result of a load and clears the in-flight flag.
func (c *iconCache) finish(k iconKey, img *iconImage, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.loading, k)
	if err != nil || img == nil {
		c.missing[k] = true
		return
	}
	c.images[k] = img
}

// iconThemeRoots returns the directories that contain icon themes. The roots
// follow the XDG base directory order so that user icons override the system
// ones, and include the Flatpak and Snap export locations.
func iconThemeRoots(env gtkEnv) []string {
	var roots []string
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir != "" {
			roots = append(roots, filepath.Clean(dir))
		}
	}
	seen := make(map[string]struct{}, 8)
	uniq := func(dirs []string) []string {
		out := dirs[:0]
		for _, d := range dirs {
			if _, ok := seen[d]; ok {
				continue
			}
			seen[d] = struct{}{}
			out = append(out, d)
		}
		return out
	}

	if env.XDGDataHome != "" {
		add(filepath.Join(filepath.Clean(env.XDGDataHome), "icons"))
	}
	if env.Home != "" {
		add(filepath.Join(env.Home, ".local", "share", "icons"))
		add(filepath.Join(env.Home, ".icons"))
	}
	dataDirs := env.XDGDataDirs
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, dir := range strings.Split(dataDirs, ":") {
		dir = strings.TrimSpace(dir)
		if dir != "" {
			add(filepath.Join(dir, "icons"))
		}
	}
	add("/usr/share/icons")
	if env.Home != "" {
		add(filepath.Join(env.Home, ".local", "share", "flatpak", "exports", "share", "icons"))
	}
	add("/var/lib/flatpak/exports/share/icons")
	add("/var/lib/snapd/desktop/icons")
	return uniq(roots)
}

// iconThemeNames returns the icon themes to search, in priority order: the
// configured theme, then hicolor, then a few common fallbacks.
func iconThemeNames(theme string) []string {
	names := []string{theme, "hicolor", "Adwaita", "breeze", "breeze-dark", "breeze_light"}
	seen := make(map[string]struct{}, len(names))
	out := names[:0]
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	return out
}

// iconSizeDirs lists the size directories of an icon theme ordered by how
// close they are to wantPx; larger sizes win ties, because downscaling looks
// better than upscaling.
func iconSizeDirs(wantPx int) []string {
	sizes := []int{16, 22, 24, 32, 48, 64, 96, 128, 256, 512, 1024}
	sort.Slice(sizes, func(i, j int) bool {
		di, dj := absInt(sizes[i]-wantPx), absInt(sizes[j]-wantPx)
		if di != dj {
			return di < dj
		}
		return sizes[i] > sizes[j]
	})
	dirs := make([]string, 0, len(sizes)*2)
	for _, n := range sizes {
		dirs = append(dirs, strconv.Itoa(n)+"x"+strconv.Itoa(n), strconv.Itoa(n))
	}
	return dirs
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// iconExtensions is the file format preference: raster icons are much cheaper
// to decode than SVGs, so they win when both exist at a comparable size.
var iconExtensions = []string{".png", ".jpg", ".jpeg", ".svg"}

// resolveIconFile finds the file for an icon name or path. It returns an empty
// string when the icon cannot be found in the environment.
func resolveIconFile(name, theme string, roots []string, wantPx int) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if filepath.IsAbs(name) || strings.HasPrefix(name, "~/") {
		path := expandHome(name)
		if isIconFile(path) {
			return path
		}
		return ""
	}
	// A name may already carry an extension ("application-x-executable.png").
	ext := strings.ToLower(filepath.Ext(name))
	base := name
	if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".svg" {
		base = strings.TrimSuffix(name, filepath.Ext(name))
	} else {
		ext = ""
	}
	explicit := ""
	if ext != "" {
		explicit = ext
	}

	for _, themeName := range iconThemeNames(theme) {
		for _, root := range roots {
			dir := filepath.Join(root, themeName)
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				continue
			}
			if path := findIconInTheme(dir, base, explicit, wantPx); path != "" {
				return path
			}
		}
	}
	// Loose icons live directly in <data dir>/pixmaps.
	for _, root := range roots {
		parent := filepath.Dir(root)
		pixmaps := filepath.Join(parent, "pixmaps")
		for _, e := range iconExtensions {
			if explicit != "" && e != explicit {
				continue
			}
			path := filepath.Join(pixmaps, base+e)
			if isIconFile(path) {
				return path
			}
		}
	}
	return ""
}

// findIconInTheme looks one icon up in one theme directory.
func findIconInTheme(themeDir, base, explicitExt string, wantPx int) string {
	dirs := iconSizeDirs(wantPx)
	// Direct children first (some themes ship apps/foo.png or foo.png).
	if explicitExt != "" {
		subs := []string{"", "apps", "scalable/apps", "symbolic/apps"}
		for _, d := range dirs {
			subs = append(subs, filepath.Join(d, "apps"), d)
		}
		for _, sub := range subs {
			if path := joinIconPath(themeDir, sub, base, explicitExt); isIconFile(path) {
				return path
			}
		}
		return ""
	}
	for _, d := range dirs {
		for _, e := range iconExtensions {
			if path := joinIconPath(themeDir, filepath.Join(d, "apps"), base, e); isIconFile(path) {
				return path
			}
		}
		// Some themes store icons without the "apps" subdirectory.
		for _, e := range iconExtensions {
			if path := joinIconPath(themeDir, d, base, e); isIconFile(path) {
				return path
			}
		}
	}
	for _, e := range iconExtensions {
		if path := joinIconPath(themeDir, "scalable/apps", base, e); isIconFile(path) {
			return path
		}
	}
	return ""
}

func joinIconPath(themeDir, sub, base, ext string) string {
	if sub == "" {
		return filepath.Join(themeDir, base+ext)
	}
	return filepath.Join(themeDir, filepath.FromSlash(sub), base+ext)
}

// isIconFile reports whether path is a readable regular file with an icon
// extension.
func isIconFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".svg":
	default:
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular() && st.Size() > 0
}

// customIconPath returns the icon file configured for the entry, if any. The
// match string is compared case-insensitively with the entry name, the binary
// name and the cleaned command.
func customIconPath(custom []customIcon, e Entry) string {
	if len(custom) == 0 {
		return ""
	}
	name := strings.ToLower(strings.TrimSpace(e.Name))
	bin := strings.ToLower(binNameOf(e.Exec))
	cmd := strings.ToLower(strings.TrimSpace(cleanExec(e.Exec)))
	for _, ic := range custom {
		match := strings.ToLower(strings.TrimSpace(ic.Match))
		if match == "" {
			continue
		}
		if match == name || match == bin || match == cmd {
			if path := expandHome(ic.Path); path != "" {
				return path
			}
		}
	}
	return ""
}

// iconSource returns the icon source name (a theme icon name or a file path)
// for an entry. ok is false when the entry has no icon at all.
func iconSource(e Entry, custom []customIcon) (string, bool) {
	if path := customIconPath(custom, e); path != "" {
		return path, true
	}
	if strings.TrimSpace(e.Icon) != "" {
		return strings.TrimSpace(e.Icon), true
	}
	return "", false
}

// loadIconFile decodes and scales one icon to fit px×px and returns a paint
// operation ready for the UI thread. It is safe to call from any goroutine.
func loadIconFile(path string, px int) (*iconImage, error) {
	if px < 1 {
		px = 16
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var src image.Image
	if strings.EqualFold(filepath.Ext(path), ".svg") {
		src, err = decodeSVGIcon(data, px)
	} else {
		src, err = decodeRasterIcon(data)
	}
	if err != nil {
		return nil, err
	}
	return newIconImage(src, px)
}

// decodeRasterIcon decodes PNG/JPEG/GIF data. The decoders are registered by
// the imports in this file (image/png is used directly for a better error).
func decodeRasterIcon(data []byte) (image.Image, error) {
	if _, err := png.DecodeConfig(bytes.NewReader(data)); err == nil {
		return png.Decode(bytes.NewReader(data))
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// decodeSVGIcon rasterizes an SVG document at the requested pixel size.
func decodeSVGIcon(data []byte, px int) (image.Image, error) {
	icon, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil, err
	}
	icon.SetTarget(0, 0, float64(px), float64(px))
	dst := image.NewRGBA(image.Rect(0, 0, px, px))
	scanner := rasterx.NewScannerGV(px, px, dst, dst.Bounds())
	dasher := rasterx.NewDasher(px, px, scanner)
	icon.Draw(dasher, 1.0)
	return dst, nil
}

// newIconImage scales img to fit a px×px square, keeping the aspect ratio, and
// wraps the result into a Gio paint operation.
func newIconImage(img image.Image, px int) (*iconImage, error) {
	if img == nil {
		return nil, fmt.Errorf("empty image")
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil, fmt.Errorf("image has no pixels")
	}
	dstRect := image.Rect(0, 0, px, px)
	if b.Dx() > b.Dy() {
		h := px * b.Dy() / b.Dx()
		if h < 1 {
			h = 1
		}
		dstRect = image.Rect(0, (px-h)/2, px, (px-h)/2+h)
	} else if b.Dy() > b.Dx() {
		w := px * b.Dx() / b.Dy()
		if w < 1 {
			w = 1
		}
		dstRect = image.Rect((px-w)/2, 0, (px-w)/2+w, px)
	}
	dst := image.NewRGBA(image.Rect(0, 0, px, px))
	xdraw.CatmullRom.Scale(dst, dstRect, img, b, xdraw.Over, nil)
	bounds := dst.Bounds()
	return &iconImage{op: paint.NewImageOp(dst), w: bounds.Dx(), h: bounds.Dy()}, nil
}

// loadIconIntoCache loads an icon in the background and reports completion via
// the returned channel. The cache records failures so that missing icons are
// not retried on every frame.
func loadIconIntoCache(c *iconCache, k iconKey, path string, px int) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		img, err := loadIconFile(path, px)
		c.finish(k, img, err)
	}()
	return done
}
