package main

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// newHeadlessWindow creates an offscreen GPU surface. Different EGL platforms
// are tried because a headless render must also work without an X11/Wayland
// session (CI): the surfaceless platform is the reliable choice there, while
// the default/x11 platforms are used when a display exists.
func newHeadlessWindow(width, height int) (*headless.Window, error) {
	orig, hadOrig := os.LookupEnv("EGL_PLATFORM")
	defer func() {
		if hadOrig {
			os.Setenv("EGL_PLATFORM", orig)
		} else {
			os.Unsetenv("EGL_PLATFORM")
		}
	}()

	candidates := []string{orig, "surfaceless", "x11", ""}
	var errs []string
	seen := map[string]bool{}
	for _, platform := range candidates {
		if seen[platform] {
			continue
		}
		seen[platform] = true
		os.Setenv("EGL_PLATFORM", platform)
		if platform == "" {
			os.Unsetenv("EGL_PLATFORM")
		}
		win, err := headless.NewWindow(width, height)
		if err == nil {
			return win, nil
		}
		errs = append(errs, fmt.Sprintf("%s: %v", platformName(platform), err))
	}
	return nil, errors.New("no usable EGL platform (" + strings.Join(errs, "; ") + ")")
}

func platformName(platform string) string {
	if platform == "" {
		return "default"
	}
	return platform
}

// renderScreenshot draws the interface once into an offscreen GPU surface and
// writes it as a PNG. It needs no X11/Wayland server, which makes it useful for
// documentation, visual checks and CI.
func renderScreenshot(m model, th *Theme, cfg config, path string) error {
	w, h := th.Width, th.Height
	if w <= 0 || h <= 0 {
		w, h = 900, 600
	}
	win, err := newHeadlessWindow(w, h)
	if err != nil {
		return err
	}
	defer win.Release()

	a := newApp(m, th, cfg, newPerfProfiler(false, 0))
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Now:         time.Now(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, h)),
	}
	a.geom = a.layout(gtx)
	// The screenshot renderer has no event loop, so wait for the icons of the
	// visible rows synchronously and redraw once they are in the cache.
	a.preloadIcons(gtx)
	var ops2 op.Ops
	gtx.Ops = &ops2
	a.geom = a.layout(gtx)
	if err := win.Frame(&ops2); err != nil {
		return fmt.Errorf("render frame: %w", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := win.Screenshot(img); err != nil {
		return fmt.Errorf("read pixels: %w", err)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		return err
	}
	fmt.Printf("screenshot written to %s (%dx%d)\n", path, w, h)
	return nil
}
