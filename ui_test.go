package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func rgbaOf(c color.NRGBA) color.RGBA {
	return color.RGBA(c)
}

// testModel is a small deterministic model: the layout tests must not depend on
// which applications are installed on the machine.
func testModel() model {
	entries := []Entry{
		{Name: "Firefox", Exec: "firefox"},
		{Name: "Files", Exec: "nautilus"},
		{Name: "Terminal", Exec: "alacritty"},
		{Name: "Text Editor", Exec: "gnome-text-editor"},
		{Name: "Calculator", Exec: "gnome-calculator"},
		{Name: "Settings", Exec: "gnome-control-center"},
		{Name: "Image Viewer", Exec: "eog"},
		{Name: "Archive Manager", Exec: "file-roller"},
		{Name: "Font Viewer", Exec: "gnome-font-viewer"},
		{Name: "Documents", Exec: "evince"},
		{Name: "Screenshot", Exec: "gnome-screenshot"},
		{Name: "Music", Exec: "lollypop"},
	}
	for i := range entries {
		entries[i].prepare()
	}
	m := model{
		all:      entries,
		filtered: entries,
		msg:      messagesFor("en"),
		cfg:      defaultConfig(),
	}
	m.filtered = append([]Entry(nil), entries...)
	return m
}

func newTestUI(t *testing.T, th *Theme, m model, size image.Point) (*App, layout.Context) {
	t.Helper()
	if th == nil {
		th = resolveThemeEnv(defaultThemeConfig(), testGTKEnv(t, testGTKSettings, testGTKCSS))
	}
	a := newApp(m, th, defaultConfig(), newPerfProfiler(false, 0))
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Now:         time.Now(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(size),
	}
	return a, gtx
}

func TestLayoutGeometry(t *testing.T) {
	a, gtx := newTestUI(t, nil, testModel(), image.Pt(900, 600))
	a.geom = a.layout(gtx)
	g := a.geom

	if g.title.Empty() || g.search.Empty() || g.list.Empty() {
		t.Fatalf("geometry has empty areas: %+v", g)
	}
	if g.search.Min.Y < g.title.Max.Y {
		t.Errorf("search field overlaps the title: title %v search %v", g.title, g.search)
	}
	if g.list.Min.Y < g.search.Max.Y {
		t.Errorf("list overlaps the search field: search %v list %v", g.search, g.list)
	}
	if g.list.Max.Y > 600 {
		t.Errorf("list leaves the window: %v", g.list)
	}
	if !g.editor.In(g.search) {
		t.Errorf("editor rect %v not inside search field %v", g.editor, g.search)
	}
	if g.rows <= 0 || g.rowH <= 0 {
		t.Fatalf("rows=%d rowH=%d, want positive", g.rows, g.rowH)
	}
	if g.listTop < g.list.Min.Y || g.listTop >= g.list.Min.Y+4 {
		t.Errorf("listTop = %d, want the list frame border offset from %d", g.listTop, g.list.Min.Y)
	}
	// The hints frame is at the bottom when hints are enabled.
	if g.hints.Empty() {
		t.Error("hints frame should be visible by default")
	}
	if !g.hints.In(image.Rect(0, 0, 900, 600)) {
		t.Errorf("hints outside the window: %v", g.hints)
	}
}

func TestLayoutRespectsThemeIndents(t *testing.T) {
	base := resolveThemeEnv(defaultThemeConfig(), testGTKEnv(t, testGTKSettings, testGTKCSS))
	baseApp, baseGtx := newTestUI(t, base, testModel(), image.Pt(900, 600))
	baseApp.geom = baseApp.layout(baseGtx)

	cfg := defaultThemeConfig()
	cfg.Indents.Window = 40
	cfg.Indents.Search = 40
	cfg.Indents.SearchVertical = 24
	roomy := resolveThemeEnv(cfg, testGTKEnv(t, testGTKSettings, testGTKCSS))
	roomyApp, roomyGtx := newTestUI(t, roomy, testModel(), image.Pt(900, 600))
	roomyApp.geom = roomyApp.layout(roomyGtx)

	if roomyApp.geom.search.Min.Y <= baseApp.geom.search.Min.Y {
		t.Errorf("larger indents should move the search field down: %d vs %d",
			roomyApp.geom.search.Min.Y, baseApp.geom.search.Min.Y)
	}
	if roomyApp.geom.search.Dx() >= baseApp.geom.search.Dx() {
		t.Errorf("larger window indent should narrow the search field: %d vs %d",
			roomyApp.geom.search.Dx(), baseApp.geom.search.Dx())
	}
	if roomyApp.geom.search.Dy() <= baseApp.geom.search.Dy() {
		t.Errorf("larger search vertical indent should make the field taller: %d vs %d",
			roomyApp.geom.search.Dy(), baseApp.geom.search.Dy())
	}
}

func TestLayoutWithoutHintsGivesListMoreRoom(t *testing.T) {
	withHints := resolveThemeEnv(defaultThemeConfig(), testGTKEnv(t, testGTKSettings, testGTKCSS))
	a1, gtx1 := newTestUI(t, withHints, testModel(), image.Pt(900, 600))
	a1.geom = a1.layout(gtx1)

	cfg := defaultThemeConfig()
	cfg.Hints.Show = false
	noHints := resolveThemeEnv(cfg, testGTKEnv(t, testGTKSettings, testGTKCSS))
	a2, gtx2 := newTestUI(t, noHints, testModel(), image.Pt(900, 600))
	a2.geom = a2.layout(gtx2)

	if a2.geom.rows <= a1.geom.rows {
		t.Errorf("without hints the list should fit more rows: %d vs %d", a2.geom.rows, a1.geom.rows)
	}
}

func TestRowAtHitTesting(t *testing.T) {
	a, gtx := newTestUI(t, nil, testModel(), image.Pt(900, 600))
	a.geom = a.layout(gtx)
	g := a.geom

	for row := 0; row < g.rows; row++ {
		pos := image.Pt(g.list.Min.X+5, g.listTop+row*g.rowH+1)
		if got := a.rowAt(pos); got != row {
			t.Errorf("rowAt(%v) = %d, want %d", pos, got, row)
		}
	}
	// Outside the list.
	if got := a.rowAt(image.Pt(g.list.Min.X+5, g.list.Min.Y-2)); got != -1 {
		t.Errorf("rowAt above the list = %d, want -1", got)
	}
	if got := a.rowAt(image.Pt(g.list.Min.X+5, g.list.Max.Y+2)); got != -1 {
		t.Errorf("rowAt below the list = %d, want -1", got)
	}
	// Scrolled list: the top visible row must map to scroll+0.
	a.scroll = 3
	pos := image.Pt(g.list.Min.X+5, g.listTop+1)
	if got := a.rowAt(pos); got != 3 {
		t.Errorf("rowAt with scroll=3 = %d, want 3", got)
	}
	// Fractional scroll: a partially scrolled row still hit-tests correctly.
	a.scroll = 3.5
	pos = image.Pt(g.list.Min.X+5, g.listTop+1)
	if got := a.rowAt(pos); got != 3 {
		t.Errorf("rowAt with scroll=3.5 = %d, want 3", got)
	}
	pos = image.Pt(g.list.Min.X+5, g.listTop+g.rowH+1)
	if got := a.rowAt(pos); got != 4 {
		t.Errorf("rowAt with scroll=3.5 one row down = %d, want 4", got)
	}
	// Last entry guard: a row index beyond the entries returns -1.
	a.scroll = float64(len(a.m.filtered))
	if got := a.rowAt(pos); got != -1 {
		t.Errorf("rowAt beyond entries = %d, want -1", got)
	}
}

func TestWheelScrolling(t *testing.T) {
	cfg := defaultThemeConfig()
	cfg.Scrolling.Speed = 2
	th := resolveThemeEnv(cfg, testGTKEnv(t, testGTKSettings, testGTKCSS))
	a, gtx := newTestUI(t, th, testModel(), image.Pt(900, 420))
	a.geom = a.layout(gtx)
	now := time.Now()

	// One wheel notch (X11 sends 10 per notch) moves Speed rows down, with
	// the movement animated towards the target.
	a.scrollBy(wheelNotch, now)
	if a.scrollTarget != 2 || a.scroll != 0 {
		t.Fatalf("after one notch scroll=%v target=%v, want 0 -> 2 (animated)", a.scroll, a.scrollTarget)
	}
	if !a.scrollAnim.active {
		t.Fatal("smooth wheel scrolling should start an animation")
	}
	a.advanceScroll(now.Add(time.Second))
	if a.scroll != 2 {
		t.Fatalf("scroll after animation = %v, want 2", a.scroll)
	}
	// Half a notch is accumulated, not dropped.
	a.scrollBy(-wheelNotch/2, now.Add(2*time.Second))
	a.advanceScroll(now.Add(3 * time.Second))
	if a.scroll != 1 {
		t.Fatalf("scroll after half a notch up = %v, want 1", a.scroll)
	}
	// Scrolling down clamps at the last page.
	for i := 0; i < 100; i++ {
		a.scrollBy(wheelNotch, now)
	}
	a.advanceScroll(now.Add(10 * time.Second))
	maxScroll := len(a.m.filtered) - a.geom.rows
	if maxScroll < 0 {
		maxScroll = 0
	}
	if a.scroll != float64(maxScroll) {
		t.Fatalf("scroll = %v, want clamped to %d", a.scroll, maxScroll)
	}
	a.scrollBy(-wheelNotch, now)
	a.advanceScroll(now.Add(2 * time.Second))
	if a.scroll != float64(maxScroll-2) {
		t.Fatalf("scroll after one notch up = %v, want %d", a.scroll, maxScroll-2)
	}
	for i := 0; i < 100; i++ {
		a.scrollBy(-wheelNotch, now)
	}
	a.advanceScroll(now.Add(10 * time.Second))
	if a.scroll != 0 {
		t.Fatalf("scroll = %v, want 0 at the top", a.scroll)
	}
	if !a.manualScroll {
		t.Error("mouse scrolling should mark the list as manually scrolled")
	}
}

func TestFractionalWheelScrollSpeed(t *testing.T) {
	cfg := defaultThemeConfig()
	cfg.Scrolling.Speed = 0.5
	th := resolveThemeEnv(cfg, testGTKEnv(t, testGTKSettings, testGTKCSS))
	a, gtx := newTestUI(t, th, testModel(), image.Pt(900, 420))
	a.geom = a.layout(gtx)
	now := time.Now()

	// Half a row per notch keeps sub-row positions instead of snapping.
	a.scrollBy(wheelNotch, now)
	a.advanceScroll(now.Add(time.Second))
	if a.scroll != 0.5 {
		t.Fatalf("scroll after half-row notch = %v, want 0.5", a.scroll)
	}
	// The partially scrolled row is drawn and hit-tested as the top row.
	if g := a.geom; a.rowAt(image.Pt(g.list.Min.X+5, g.listTop+1)) != 0 {
		t.Error("partially visible first row should hit-test as row 0")
	}
	a.scrollBy(wheelNotch, now.Add(2*time.Second))
	a.advanceScroll(now.Add(3 * time.Second))
	if a.scroll != 1 {
		t.Fatalf("scroll after two half-row notches = %v, want 1", a.scroll)
	}
}

func TestNaturalScrolling(t *testing.T) {
	cfg := defaultThemeConfig()
	cfg.Scrolling.Natural = true
	cfg.Scrolling.Smooth = false
	th := resolveThemeEnv(cfg, testGTKEnv(t, testGTKSettings, testGTKCSS))
	a, gtx := newTestUI(t, th, testModel(), image.Pt(900, 420))
	a.geom = a.layout(gtx)
	a.scroll = 4
	a.scrollTarget = 4

	// Natural scrolling: a wheel-down notch scrolls the content up.
	a.scrollBy(wheelNotch, time.Now())
	if a.scroll != 3 {
		t.Fatalf("natural scroll after wheel down = %v, want 3", a.scroll)
	}
	a.scrollBy(-wheelNotch, time.Now())
	if a.scroll != 4 {
		t.Fatalf("natural scroll after wheel up = %v, want 4", a.scroll)
	}
}

func TestArrowNavigationKeepsSelectionScreenPosition(t *testing.T) {
	a, gtx := newTestUI(t, nil, testModel(), image.Pt(900, 420))
	a.geom = a.layout(gtx)
	now := time.Now()

	// Cursor on screen row 2 (cursor 3, scroll 1).
	a.scroll = 1
	a.scrollTarget = 1
	a.m.cursor = 3
	old := a.m.cursor
	a.m.MoveDown()
	a.manualScroll = false
	a.followCursor(old, now)
	if a.scrollTarget != 2 {
		t.Fatalf("target after moving selection down = %v, want 2 (same screen row)", a.scrollTarget)
	}
	a.advanceScroll(now.Add(time.Second))
	if got := a.m.cursor - int(a.scroll); got != 2 {
		t.Errorf("selection screen row = %d, want 2", got)
	}

	// Pressing down at the top scrolls the list immediately, keeping the
	// selection at the same screen row instead of moving it to the edge.
	a.scroll = 0
	a.scrollTarget = 0
	a.m.cursor = 0
	old = a.m.cursor
	a.m.MoveDown()
	a.manualScroll = false
	a.followCursor(old, now)
	a.advanceScroll(now.Add(time.Second))
	if a.scroll != 1 || a.m.cursor != 1 {
		t.Fatalf("scroll=%v cursor=%d, want 1/1 after moving down from the top", a.scroll, a.m.cursor)
	}

	// At the end of the list the scroll clamps and the selection moves
	// within the viewport.
	a.m.cursor = len(a.m.filtered) - 1
	a.scroll = float64(len(a.m.filtered) - a.geom.rows)
	a.scrollTarget = a.scroll
	if a.m.cursor > 0 {
		old = a.m.cursor - 1
		a.m.cursor = old
		a.m.MoveDown()
		a.manualScroll = false
		a.followCursor(old, now)
		a.advanceScroll(now.Add(time.Second))
		want := float64(len(a.m.filtered) - a.geom.rows)
		if a.scroll != want {
			t.Errorf("scroll at the end = %v, want clamped to %v", a.scroll, want)
		}
	}
}

func TestScrollbarGeometry(t *testing.T) {
	a, gtx := newTestUI(t, nil, testModel(), image.Pt(900, 420))
	a.geom = a.layout(gtx)
	g := a.geom
	if g.scrollbar.Empty() {
		t.Fatal("scrollbar should be shown when the list scrolls")
	}
	if !g.scrollbar.In(g.list) {
		t.Errorf("scrollbar %v is outside the list frame %v", g.scrollbar, g.list)
	}
	if gap := g.list.Max.X - g.scrollbar.Max.X; gap < 2 {
		t.Errorf("scrollbar gap to the frame = %d, want >= 2 px (it should not overlap the frame)", gap)
	}
	if g.scrollbar.Dx() < 3 {
		t.Errorf("scrollbar width = %d, want at least 3 px", g.scrollbar.Dx())
	}
	if g.scrollThumb.Empty() {
		t.Fatal("scrollbar thumb should be visible")
	}
	if !g.scrollThumb.In(g.scrollbar) {
		t.Errorf("thumb %v is outside the track %v", g.scrollThumb, g.scrollbar)
	}
}

func TestScrollbarDrag(t *testing.T) {
	a, gtx := newTestUI(t, nil, testModel(), image.Pt(900, 420))
	a.geom = a.layout(gtx)
	g := a.geom
	if g.scrollbar.Empty() {
		t.Fatal("scrollbar should be visible")
	}
	// Click below the thumb: the list jumps towards the end.
	below := image.Pt(g.scrollbar.Min.X+1, g.scrollbar.Max.Y-1)
	if a.pressAt(below) {
		t.Fatal("a scrollbar click must not launch an entry")
	}
	if !a.sbDrag {
		t.Fatal("pressing the scrollbar should start dragging")
	}
	if a.scroll == 0 {
		t.Fatal("pressing below the thumb should scroll the list")
	}
	// Dragging to the very top scrolls back to the first entry.
	a.dragScrollbar(image.Pt(g.scrollbar.Min.X, g.scrollbar.Min.Y))
	if a.scroll != 0 {
		t.Fatalf("scroll after dragging to the top = %v, want 0", a.scroll)
	}
	a.handlePointerRelease()
	if a.sbDrag {
		t.Error("releasing the pointer should stop scrollbar dragging")
	}
}

func TestClickRunsEntry(t *testing.T) {
	m := testModel()
	// "true" is a harmless command, so the test can exercise the real launch
	// path without starting an application.
	m.all = []Entry{{Name: "True", Exec: "true"}}
	m.all[0].prepare()
	m.filtered = append([]Entry(nil), m.all...)
	a, gtx := newTestUI(t, nil, m, image.Pt(700, 400))
	a.geom = a.layout(gtx)
	g := a.geom
	pos := image.Pt(g.list.Min.X+20, g.listTop+1)
	if !a.pressAt(pos) {
		t.Fatal("a click on a row should select and launch it")
	}
	if a.m.cursor != 0 {
		t.Fatalf("cursor after the click = %d, want 0", a.m.cursor)
	}
	if !a.m.navigated {
		t.Error("clicking a row should mark it as explicitly selected")
	}
	// handlePointer launches the entry when pressAt reports a row hit.
	a.activate()
	if !a.m.quitAfterRun {
		t.Error("clicking a row should run the entry")
	}
	if !a.syncEditor {
		t.Error("running an entry should sync the search field")
	}
}

func TestTitleAndHintsVisibility(t *testing.T) {
	base := resolveThemeEnv(defaultThemeConfig(), testGTKEnv(t, testGTKSettings, testGTKCSS))
	a1, gtx1 := newTestUI(t, base, testModel(), image.Pt(900, 600))
	a1.geom = a1.layout(gtx1)

	cfg := defaultThemeConfig()
	cfg.Title.Show = false
	cfg.Hints.Show = false
	hidden := resolveThemeEnv(cfg, testGTKEnv(t, testGTKSettings, testGTKCSS))
	a2, gtx2 := newTestUI(t, hidden, testModel(), image.Pt(900, 600))
	a2.geom = a2.layout(gtx2)

	if !a2.geom.title.Empty() {
		t.Errorf("disabled title still has a rect: %v", a2.geom.title)
	}
	if a2.geom.search.Min.Y >= a1.geom.search.Min.Y {
		t.Errorf("without a title the search field should move up: %d vs %d",
			a2.geom.search.Min.Y, a1.geom.search.Min.Y)
	}
	if !a2.geom.hints.Empty() {
		t.Errorf("disabled hints still have a rect: %v", a2.geom.hints)
	}
	if a2.geom.rows <= a1.geom.rows {
		t.Errorf("without title and hints the list should fit more rows: %d vs %d",
			a2.geom.rows, a1.geom.rows)
	}
}

func TestIconsChangeRowHeight(t *testing.T) {
	cfg := defaultThemeConfig()
	cfg.Icons.Enabled = true
	cfg.Icons.Size = 44
	withIcons := resolveThemeEnv(cfg, testGTKEnv(t, testGTKSettings, testGTKCSS))
	a1, gtx1 := newTestUI(t, withIcons, testModel(), image.Pt(900, 600))
	a1.geom = a1.layout(gtx1)

	cfg.Icons.Enabled = false
	noIcons := resolveThemeEnv(cfg, testGTKEnv(t, testGTKSettings, testGTKCSS))
	a2, gtx2 := newTestUI(t, noIcons, testModel(), image.Pt(900, 600))
	a2.geom = a2.layout(gtx2)

	if a1.geom.rowH <= a2.geom.rowH {
		t.Errorf("icon rows should be taller: %d vs %d", a1.geom.rowH, a2.geom.rowH)
	}
	if a1.geom.rows >= a2.geom.rows {
		t.Errorf("icon rows should reduce the visible rows: %d vs %d", a1.geom.rows, a2.geom.rows)
	}
}

func TestPreloadIconsLoadsCustomIcon(t *testing.T) {
	iconPath := writeTestPNG(t, filepath.Join(t.TempDir(), "custom.png"), 8, 8, color.NRGBA{G: 0xff, A: 0xff})
	cfg := defaultThemeConfig()
	cfg.Icons.Custom = []customIcon{{Match: "Firefox", Path: iconPath}}
	th := resolveThemeEnv(cfg, testGTKEnv(t, testGTKSettings, testGTKCSS))

	m := testModel()
	m.filtered = m.filtered[:1]
	a, gtx := newTestUI(t, th, m, image.Pt(900, 400))
	a.geom = a.layout(gtx)
	a.preloadIcons(gtx)

	px := gtx.Dp(unit.Dp(th.Icons.Size))
	img, ok := a.icons.get(iconKey{name: iconPath, px: px})
	if !ok || img == nil {
		t.Fatalf("custom icon was not loaded for px=%d", px)
	}
	if img.w != px || img.h != px {
		t.Errorf("icon size = %dx%d, want %dx%d", img.w, img.h, px, px)
	}
}

func TestEnsureVisibleKeepsCursorInView(t *testing.T) {
	a, gtx := newTestUI(t, nil, testModel(), image.Pt(900, 600))
	a.geom = a.layout(gtx)
	rows := a.geom.rows

	a.m.cursor = len(a.m.filtered) - 1
	a.scroll = 0
	a.scrollTarget = 0
	a.ensureVisible()
	if float64(a.m.cursor) < a.scroll || float64(a.m.cursor) >= a.scroll+float64(rows) {
		t.Errorf("cursor %d not visible in scroll range [%v,%v)", a.m.cursor, a.scroll, a.scroll+float64(rows))
	}

	a.m.cursor = 0
	a.scroll = 5
	a.ensureVisible()
	if a.scroll != 0 {
		t.Errorf("scroll = %v, want 0 after moving the cursor to the top", a.scroll)
	}
}

func TestNavigationFromKeyboardIsVisible(t *testing.T) {
	a, gtx := newTestUI(t, nil, testModel(), image.Pt(900, 340))
	a.geom = a.layout(gtx)
	for i := 0; i < len(a.m.filtered)-1; i++ {
		old := a.m.cursor
		a.m.MoveDown()
		a.manualScroll = false
		a.followCursor(old, gtx.Now)
		a.advanceScroll(gtx.Now.Add(time.Second))
		a.ensureVisible()
		if float64(a.m.cursor) < a.scroll || float64(a.m.cursor) >= a.scroll+float64(a.geom.rows) {
			t.Fatalf("cursor %d outside visible rows [%v,%v)", a.m.cursor, a.scroll, a.scroll+float64(a.geom.rows))
		}
	}
}

func TestRenderHeadlessPNG(t *testing.T) {
	th := resolveThemeEnv(defaultThemeConfig(), testGTKEnv(t, testGTKSettings, testGTKCSS))
	m := testModel()
	a := newApp(m, th, defaultConfig(), newPerfProfiler(false, 0))

	win, err := newHeadlessWindow(900, 600)
	if err != nil {
		t.Skipf("no usable EGL platform for headless rendering: %v", err)
	}
	defer win.Release()

	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Now:         time.Now(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(900, 600)),
	}
	a.geom = a.layout(gtx)
	if err := win.Frame(&ops); err != nil {
		t.Fatalf("render frame: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 900, 600))
	if err := win.Screenshot(img); err != nil {
		t.Fatalf("screenshot: %v", err)
	}

	// Background pixel: the window padding area shows the theme background.
	if got := img.RGBAAt(2, 2); got != rgbaOf(th.Bg) {
		t.Errorf("corner pixel = %v, want the theme background %v", got, th.Bg)
	}

	// The selected row must be painted with the selection color.
	selPixels := 0
	selection := rgbaOf(th.Selection)
	for y := a.geom.listTop; y < a.geom.listTop+a.geom.rowH && y < 600; y++ {
		for x := a.geom.list.Min.X; x < a.geom.list.Max.X; x++ {
			if img.RGBAAt(x, y) == selection {
				selPixels++
			}
		}
	}
	if selPixels == 0 {
		t.Error("selected row is not painted with the selection color")
	}

	// A blank frame is the typical failure when the font collection or the
	// theme resolver are broken; catch it by requiring several distinct colors.
	seen := map[color.RGBA]bool{}
	for y := 0; y < 600; y += 7 {
		for x := 0; x < 900; x += 7 {
			seen[img.RGBAAt(x, y)] = true
		}
	}
	if len(seen) < 8 {
		t.Errorf("frame looks blank: only %d distinct colors", len(seen))
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if buf.Len() < 2000 {
		t.Errorf("PNG is suspiciously small: %d bytes", buf.Len())
	}
}

func TestRenderScreenshotFile(t *testing.T) {
	th := resolveThemeEnv(defaultThemeConfig(), testGTKEnv(t, testGTKSettings, testGTKCSS))
	dir := t.TempDir()
	path := filepath.Join(dir, "shot.png")
	if err := renderScreenshot(testModel(), th, defaultConfig(), path); err != nil {
		t.Skipf("headless rendering unavailable: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got != image.Pt(th.Width, th.Height) {
		t.Errorf("screenshot size = %v, want %v", got, image.Pt(th.Width, th.Height))
	}
}
