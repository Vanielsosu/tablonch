package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// These benchmarks cover the two costs a GUI launcher pays per interaction:
// building the layout tree (pure CPU, no display) and submitting/drawing it on
// the GPU. The model-side costs live in bench_test.go.

func benchUI(b *testing.B, th *Theme, size image.Point) (*App, *layout.Context) {
	b.Helper()
	if th == nil {
		th = resolveThemeEnv(defaultThemeConfig(), testGTKEnv(b, testGTKSettings, testGTKCSS))
	}
	m := testModel()
	a := newApp(m, th, defaultConfig(), newPerfProfiler(false, 0))
	var ops op.Ops
	gtx := &layout.Context{
		Ops:         &ops,
		Now:         time.Now(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(size),
	}
	return a, gtx
}

// BenchmarkLayoutFrame measures rebuilding the whole widget tree for one frame
// (the work done on every keystroke and resize).
func BenchmarkLayoutFrame(b *testing.B) {
	a, gtx := benchUI(b, nil, image.Pt(900, 600))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		gtx.Ops.Reset()
		a.geom = a.layout(*gtx)
	}
}

// BenchmarkLayoutFrameScrolled measures the same with a scrolled, filtered
// list, where the row loop starts at the scroll offset.
func BenchmarkLayoutFrameScrolled(b *testing.B) {
	a, gtx := benchUI(b, nil, image.Pt(900, 340))
	a.m.SetQuery("e")
	a.scroll = 2
	a.geom = a.layout(*gtx)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		gtx.Ops.Reset()
		a.geom = a.layout(*gtx)
	}
}

// BenchmarkRenderFrame measures a complete frame including the GPU submission
// through the headless EGL surface (software rasterizer, llvmpipe).
func BenchmarkRenderFrame(b *testing.B) {
	win, err := newHeadlessWindow(900, 600)
	if err != nil {
		b.Skipf("no usable EGL platform: %v", err)
	}
	defer win.Release()

	a, gtx := benchUI(b, nil, image.Pt(900, 600))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		gtx.Ops.Reset()
		a.geom = a.layout(*gtx)
		if err := win.Frame(gtx.Ops); err != nil {
			b.Fatalf("frame: %v", err)
		}
	}
}

// BenchmarkThemeResolve measures theme resolution, which includes reading the
// GTK theme CSS and running fontconfig (fc-match) for the font files.
func BenchmarkThemeResolve(b *testing.B) {
	env := testGTKEnv(b, testGTKSettings, testGTKCSS)
	cfg := defaultThemeConfig()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if th := resolveThemeEnv(cfg, env); th.Fonts.Shaper == nil {
			b.Fatal("theme without a shaper")
		}
	}
}

// BenchmarkResolveGTK measures reading settings.ini and parsing the theme CSS.
func BenchmarkResolveGTK(b *testing.B) {
	env := currentGTKEnv()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if gt := resolveGTK(env); len(gt.Notes) > 0 && false {
			b.Fatal(gt.Notes)
		}
	}
}

// BenchmarkLoadFontSet measures fontconfig lookups and font parsing, which
// dominate theme resolution.
func BenchmarkLoadFontSet(b *testing.B) {
	gt := resolveGTK(currentGTKEnv())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if fs := loadFontSet(themeFonts{}, gt); fs.Shaper == nil {
			b.Fatal("no shaper")
		}
	}
}

// BenchmarkKeystrokes is the GUI counterpart of the old
// BenchmarkKeystrokes (Update+View per key): it applies the key to the model
// and rebuilds the whole frame, which is what happens on every keystroke.
func BenchmarkKeystrokes(b *testing.B) {
	a, gtx := benchUI(b, nil, image.Pt(900, 600))
	keys := []string{"f", "i", "r", "e", "backspace", "down", "ф"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		switch keys[i%len(keys)] {
		case "backspace":
			if len(a.m.filter) > 0 {
				a.m.SetQuery(a.m.filter[:len(a.m.filter)-1])
			}
		case "down":
			a.m.MoveDown()
		default:
			a.m.SetQuery(a.m.filter + keys[i%len(keys)])
		}
		gtx.Ops.Reset()
		a.geom = a.layout(*gtx)
	}
}
