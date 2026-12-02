package main

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// ---------------------------------------------------------------------------
// The Gio application: window, event loop and input handling.
// ---------------------------------------------------------------------------

// eventMsg is anything sent from a background goroutine to the UI thread.
type eventMsg interface{ isEventMsg() }

func (binNamesMsg) isEventMsg()    {}
func (flagsLoadedMsg) isEventMsg() {}
func (iconReadyMsg) isEventMsg()   {}

// iconReadyMsg tells the UI thread that a background icon load finished.
type iconReadyMsg struct{}

const (
	minWindowWidth  = 360
	minWindowHeight = 240
)

// App is the running GUI.
type App struct {
	win *app.Window
	ops op.Ops
	mat *material.Theme

	th  *Theme
	m   model
	cfg config

	editor  widget.Editor
	focused bool

	geom     geometry
	listTag  struct{}
	scroll   int
	scrollPx float32
	hover    int

	// icons caches decoded application icons; loading happens in the
	// background so that the first frame never waits for disk or SVG.
	icons *iconCache

	// Scrollbar drag state: dragging starts when the scrollbar is pressed and
	// sbGrab is the offset of the press inside the thumb.
	sbDrag       bool
	sbGrab       int
	manualScroll bool

	syncEditor bool
	refocus    bool

	msgCh     chan eventMsg
	closeOnce sync.Once
	quitFlag  bool

	perf *perfProfiler

	keyFilters     []event.Filter
	pointerFilters []event.Filter
}

// newApp builds the GUI around an already loaded model.
func newApp(m model, th *Theme, cfg config, perf *perfProfiler) *App {
	a := &App{
		win:     new(app.Window),
		th:      th,
		m:       m,
		cfg:     cfg,
		focused: true,
		hover:   -1,
		msgCh:   make(chan eventMsg, 64),
		perf:    perf,
		icons:   newIconCache(),
	}
	a.mat = &material.Theme{
		Shaper: th.Fonts.Shaper,
		Palette: material.Palette{
			Fg:         th.Fg,
			Bg:         th.Bg,
			ContrastBg: th.Accent,
			ContrastFg: th.AccentText,
		},
		TextSize: th.Fonts.Size,
		Face:     font.Typeface(th.Fonts.Family),
	}
	a.editor.SingleLine = true
	a.editor.Submit = true
	a.editor.InputHint = key.HintText

	a.refocus = true
	a.buildFilters()
	return a
}

// buildFilters prepares the event filters once: they only depend on the
// editor, which is stable for the lifetime of the window.
func (a *App) buildFilters() {
	allMods := key.ModShift | key.ModCtrl | key.ModAlt | key.ModSuper
	focus := &a.editor
	a.keyFilters = []event.Filter{
		key.Filter{Focus: focus, Name: key.NameEscape},
		key.Filter{Focus: focus, Name: key.NameTab, Optional: key.ModShift},
		key.Filter{Focus: focus, Name: key.NameEnter},
		key.Filter{Focus: focus, Name: key.NameReturn},
		key.Filter{Focus: focus, Name: key.NameUpArrow, Optional: allMods},
		key.Filter{Focus: focus, Name: key.NameDownArrow, Optional: allMods},
		key.Filter{Focus: focus, Name: key.NamePageUp, Optional: allMods},
		key.Filter{Focus: focus, Name: key.NamePageDown, Optional: allMods},
		key.Filter{Focus: focus, Name: key.NameHome, Optional: allMods},
		key.Filter{Focus: focus, Name: key.NameEnd, Optional: allMods},
		key.Filter{Focus: focus, Name: "C", Required: key.ModCtrl},
		key.Filter{Focus: focus, Name: "Q", Required: key.ModCtrl},
	}
	a.pointerFilters = []event.Filter{
		pointer.Filter{
			Target: &a.listTag,
			Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Drag |
				pointer.Enter | pointer.Leave | pointer.Scroll,
			// The zero ScrollRange would clamp every wheel delta to 0, so the
			// ranges must be explicit or wheel scrolling never arrives.
			ScrollX: pointer.ScrollRange{Min: -1e6, Max: 1e6},
			ScrollY: pointer.ScrollRange{Min: -1e6, Max: 1e6},
		},
	}
}

// run opens the window and processes its events until it is closed.
func (a *App) run() error {
	a.win.Option(
		app.Title(appName),
		app.Size(unit.Dp(a.th.Width), unit.Dp(a.th.Height)),
		app.MinSize(unit.Dp(minWindowWidth), unit.Dp(minWindowHeight)),
	)
	a.perf.mark("window created")

	go a.backgroundScan()

	for {
		switch e := a.win.Event().(type) {
		case app.FrameEvent:
			if a.perf.firstFrame.IsZero() {
				a.perf.markFirstFrame(time.Now())
			}
			gtx := app.NewContext(&a.ops, e)
			a.frame(gtx)
			e.Frame(gtx.Ops)
			a.perf.frameDone(e.Now)
			if a.perf.maxFrames > 0 {
				// Benchmark mode draws back to back instead of waiting for
				// user input; this measures the cost of a frame, not the
				// display refresh rate.
				a.win.Invalidate()
			}
			if a.perf.shouldStop() {
				a.quit()
			}
		case *app.ClosingEvent:
			// The window closes by default; nothing to preserve.
		case app.DestroyEvent:
			return e.Err
		}
	}
}

// frame handles input and draws one frame.
func (a *App) frame(gtx layout.Context) {
	start := time.Now()
	a.perf.window = [2]int{gtx.Constraints.Max.X, gtx.Constraints.Max.Y}
	a.fetchMessages()
	a.perf.simulateInput(&a.m)
	a.handlePointer(gtx)
	a.handleKeys(gtx)

	// Changes made by Tab completion or by launching a substitute must be
	// pushed back into the text editor.
	if a.syncEditor {
		a.setEditorText(a.m.filter)
		a.syncEditor = false
	}
	if a.refocus {
		gtx.Execute(key.FocusCmd{Tag: &a.editor})
		a.refocus = false
	}

	// Typed text travels from the editor into the model.
	if _, changed := a.editor.Update(gtx); changed {
		if txt := a.editor.Text(); txt != a.m.filter {
			t0 := time.Now()
			a.m.SetQuery(txt)
			a.manualScroll = false
			a.perf.recordRefilter(time.Since(t0))
		}
	}

	a.geom = a.layout(gtx)
	a.ensureVisible()
	a.requestIcons(gtx)
	a.perf.recordBuild(time.Since(start))
}

// preloadIcons loads the icons of the visible rows synchronously. It is used by
// the offscreen screenshot renderer, which has no event loop to deliver the
// background icon loads.
func (a *App) preloadIcons(gtx layout.Context) {
	th := a.th
	if !th.Icons.Enabled || a.icons == nil {
		return
	}
	px := gtx.Dp(unit.Dp(th.Icons.Size))
	if px < 1 {
		return
	}
	start, end := a.scroll, a.scroll+a.geom.rows+2
	if end > len(a.m.filtered) {
		end = len(a.m.filtered)
	}
	for i := start; i < end; i++ {
		if i < 0 {
			continue
		}
		e := a.m.filtered[i]
		name, ok := iconSource(e, th.Icons.Custom)
		if !ok {
			continue
		}
		key := iconKey{name: name, px: px}
		if _, found := a.icons.get(key); found {
			continue
		}
		path := name
		if !filepath.IsAbs(path) {
			path = resolveIconFile(path, th.Icons.Theme, th.Icons.Dirs, px)
		}
		if path == "" {
			a.icons.finish(key, nil, os.ErrNotExist)
			continue
		}
		img, err := loadIconFile(path, px)
		a.icons.finish(key, img, err)
	}
}

// requestIcons schedules background decoding for the icons of the visible
// rows. Until an icon is ready the row draws a monogram placeholder.
func (a *App) requestIcons(gtx layout.Context) {
	th := a.th
	if !th.Icons.Enabled || a.icons == nil {
		return
	}
	px := gtx.Dp(unit.Dp(th.Icons.Size))
	if px < 1 {
		return
	}
	start, end := a.scroll, a.scroll+a.geom.rows+2
	if end > len(a.m.filtered) {
		end = len(a.m.filtered)
	}
	for i := start; i < end; i++ {
		if i < 0 {
			continue
		}
		e := a.m.filtered[i]
		name, ok := iconSource(e, th.Icons.Custom)
		if !ok {
			continue
		}
		key := iconKey{name: name, px: px}
		if !a.icons.begin(key) {
			continue
		}
		go func(key iconKey, path string) {
			if !filepath.IsAbs(path) {
				if resolved := resolveIconFile(path, a.th.Icons.Theme, a.th.Icons.Dirs, key.px); resolved != "" {
					path = resolved
				} else {
					a.icons.finish(key, nil, os.ErrNotExist)
					a.msgCh <- iconReadyMsg{}
					a.win.Invalidate()
					return
				}
			}
			img, err := loadIconFile(path, key.px)
			a.icons.finish(key, img, err)
			a.msgCh <- iconReadyMsg{}
			a.win.Invalidate()
		}(key, name)
	}
}

// setEditorText replaces the editor content and puts the caret at the end.
func (a *App) setEditorText(s string) {
	if a.editor.Text() == s {
		return
	}
	a.editor.SetText(s)
	n := len([]rune(s))
	a.editor.SetCaret(n, n)
}

// handleKeys handles navigation and the launcher actions. It must run before
// the editor consumes its events.
func (a *App) handleKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(a.keyFilters...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		a.focused = true
		t0 := time.Now()
		switch ke.Name {
		case key.NameEscape:
			a.quit()
		case key.NameTab:
			a.tabComplete()
		case key.NameEnter, key.NameReturn:
			a.activate()
		case key.NameUpArrow:
			a.m.MoveUp()
		case key.NameDownArrow:
			a.m.MoveDown()
		case key.NamePageUp:
			a.m.MovePage(-a.pageSize())
		case key.NamePageDown:
			a.m.MovePage(a.pageSize())
		case key.NameHome:
			a.m.MoveHome()
		case key.NameEnd:
			a.m.MoveEnd()
		case "C", "Q":
			// Ctrl+C and Ctrl+Q are matched by their filters only with the
			// control modifier pressed.
			a.quit()
		}
		switch ke.Name {
		case key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown,
			key.NameHome, key.NameEnd:
			a.manualScroll = false
		}
		a.perf.recordKeystroke(time.Since(t0))
	}
}

// pageSize is the number of rows visible in the list (one page).
func (a *App) pageSize() int {
	if a.geom.rows > 0 {
		return a.geom.rows
	}
	return 10
}

// tabComplete runs Tab completion: binary names for a single word, man flags
// for a command with arguments. Reading the man page happens in the background.
func (a *App) tabComplete() {
	cmd := a.m.cycleTab()
	if cmd != "" {
		go func(cmd string) {
			msg := readFlags(cmd)
			a.msgCh <- msg
			a.win.Invalidate()
		}(cmd)
	}
	a.syncEditor = true
}

// activate launches the current target.
func (a *App) activate() {
	a.m.run()
	a.syncEditor = true
	if a.m.quitAfterRun {
		a.quit()
	}
}

// quit asks the window to close. It is safe to call more than once.
func (a *App) quit() {
	a.closeOnce.Do(func() {
		a.quitFlag = true
		a.win.Perform(system.ActionClose)
	})
}

// backgroundScan loads the Tab candidates without delaying the first frame.
func (a *App) backgroundScan() {
	names := scanBinNames(a.m.cfg.BinDirs)
	a.msgCh <- binNamesMsg{names: names}
	a.win.Invalidate()
}

// fetchMessages applies the results of background work.
func (a *App) fetchMessages() {
	for {
		select {
		case msg := <-a.msgCh:
			switch m := msg.(type) {
			case binNamesMsg:
				a.m.setBinNames(m.names)
			case flagsLoadedMsg:
				a.m.applyFlags(m)
				a.syncEditor = true
			case iconReadyMsg:
				// The icon is already in the cache; the frame below draws it.
			}
		default:
			return
		}
	}
}

// handlePointer handles clicks, hover, wheel scrolling and scrollbar dragging
// inside the result list.
func (a *App) handlePointer(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(a.pointerFilters...)
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pos := image.Pt(int(pe.Position.X), int(pe.Position.Y))
		switch pe.Kind {
		case pointer.Press:
			if pe.Buttons&pointer.ButtonPrimary == 0 {
				continue
			}
			if a.pressAt(pos) {
				a.activate()
			}
		case pointer.Release:
			a.handlePointerRelease()
		case pointer.Move:
			if a.sbDrag {
				a.dragScrollbar(pos)
				continue
			}
			if pos.In(a.geom.list) {
				a.hover = a.rowAt(pos)
			} else {
				a.hover = -1
			}
		case pointer.Drag:
			if a.sbDrag {
				a.dragScrollbar(pos)
			}
		case pointer.Leave:
			a.hover = -1
			a.sbDrag = false
		case pointer.Scroll:
			a.scrollBy(pe.Scroll.Y)
		}
	}
}

// pressAt handles a primary-button press. It returns true when the entry under
// the cursor must be launched. A press on the scrollbar starts a drag instead.
func (a *App) pressAt(pos image.Point) bool {
	g := a.geom
	if !pos.In(g.list) {
		return false
	}
	if g.scrollbar.Empty() == false && pos.In(g.scrollbar.Inset(-gtxPad)) {
		a.sbDrag = true
		a.sbGrab = pos.Y - g.scrollThumb.Min.Y
		if a.sbGrab < 0 || a.sbGrab > g.scrollThumb.Dy() {
			// Press on the track: jump so that the thumb centers on the pointer.
			a.sbGrab = g.scrollThumb.Dy() / 2
		}
		a.dragScrollbar(pos)
		return false
	}
	idx := a.rowAt(pos)
	if idx < 0 {
		return false
	}
	a.m.SelectRow(idx)
	a.hover = idx
	a.refocus = true
	a.manualScroll = false
	// A click on an entry runs it: the launcher is a "click and go" window and
	// the selected row is already the target of Enter.
	return true
}

// gtxPad is the extra hit area around the scrollbar in pixels.
const gtxPad = 2

// dragScrollbar scrolls the list so that the thumb follows the pointer.
func (a *App) dragScrollbar(pos image.Point) {
	g := a.geom
	track := g.scrollbar
	if track.Empty() || g.scrollThumb.Empty() {
		return
	}
	maxScroll := len(a.m.filtered) - g.rows
	if maxScroll <= 0 {
		return
	}
	span := track.Dy() - g.scrollThumb.Dy()
	if span <= 0 {
		return
	}
	rel := pos.Y - a.sbGrab - track.Min.Y
	if rel < 0 {
		rel = 0
	}
	if rel > span {
		rel = span
	}
	a.scroll = int(math.Round(float64(rel) * float64(maxScroll) / float64(span)))
	a.manualScroll = true
	a.clampScroll()
}

// handlePointerRelease ends a scrollbar drag.
func (a *App) handlePointerRelease() {
	a.sbDrag = false
}

// rowAt returns the index of the entry under pos, or -1.
func (a *App) rowAt(pos image.Point) int {
	g := a.geom
	if g.rowH <= 0 || g.rows <= 0 {
		return -1
	}
	if pos.Y < g.list.Min.Y || pos.Y >= g.list.Max.Y {
		return -1
	}
	row := (pos.Y - g.listTop) / g.rowH
	if row < 0 || row >= g.rows {
		return -1
	}
	idx := a.scroll + row
	if idx < 0 || idx >= len(a.m.filtered) {
		return -1
	}
	return idx
}

// scrollDirection returns the effective wheel delta for the configured
// scrolling mode: positive scrolls towards the end of the list.
func (a *App) scrollDirection(dy float32) float32 {
	if a.th.Scrolling.Natural {
		return -dy
	}
	return dy
}

// wheelNotch is the scroll delta of one mouse-wheel notch. X11 sends ±10 for
// one notch, Wayland and trackpads send fractions of it, so the value is
// always converted to notches before it is applied.
const wheelNotch = 10

// scrollBy scrolls the list by a wheel delta (positive = down). One notch
// moves [theme.scrolling] rows and natural scrolling inverts the direction.
func (a *App) scrollBy(dy float32) {
	if a.geom.rows <= 0 {
		return
	}
	speed := float32(a.th.Scrolling.Speed)
	if speed < 1 {
		speed = 1
	}
	a.scrollPx += a.scrollDirection(dy) / wheelNotch * speed
	shift := int(a.scrollPx)
	if shift == 0 {
		return
	}
	a.scrollPx -= float32(shift)
	a.scroll += shift
	a.manualScroll = true
	a.clampScroll()
}

// clampScroll keeps the scroll offset inside the list.
func (a *App) clampScroll() {
	maxScroll := len(a.m.filtered) - a.geom.rows
	if maxScroll < 0 {
		maxScroll = 0
	}
	if a.scroll > maxScroll {
		a.scroll = maxScroll
	}
	if a.scroll < 0 {
		a.scroll = 0
	}
}

// ensureVisible scrolls the list so the cursor is on screen. While the user is
// scrolling with the wheel or dragging the scrollbar the view is left alone,
// otherwise the selection would snap back on every frame.
func (a *App) ensureVisible() {
	a.clampScroll()
	if a.manualScroll {
		return
	}
	rows := a.geom.rows
	if rows <= 0 {
		return
	}
	if a.m.cursor < a.scroll {
		a.scroll = a.m.cursor
	}
	if a.m.cursor >= a.scroll+rows {
		a.scroll = a.m.cursor - rows + 1
	}
	a.clampScroll()
}
