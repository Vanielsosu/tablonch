package main

import (
	"image"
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

	syncEditor bool
	refocus    bool

	msgCh     chan eventMsg
	closeOnce sync.Once
	quitFlag  bool

	lastClick    time.Time
	lastClickRow int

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
			Kinds:  pointer.Press | pointer.Move | pointer.Enter | pointer.Leave | pointer.Scroll,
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
			a.perf.recordRefilter(time.Since(t0))
		}
	}

	a.geom = a.layout(gtx)
	a.ensureVisible()
	a.perf.recordBuild(time.Since(start))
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
			}
		default:
			return
		}
	}
}

// handlePointer handles clicks, hover and scrolling inside the result list.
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
			if !pe.Buttons.Contain(pointer.ButtonPrimary) || !pos.In(a.geom.list) {
				continue
			}
			idx := a.rowAt(pos)
			if idx < 0 {
				continue
			}
			a.m.SelectRow(idx)
			now := gtx.Now
			double := !a.lastClick.IsZero() &&
				now.Sub(a.lastClick) < 450*time.Millisecond &&
				a.lastClickRow == idx
			a.lastClick = now
			a.lastClickRow = idx
			a.refocus = true
			if double {
				a.activate()
			}
		case pointer.Move:
			if pos.In(a.geom.list) {
				a.hover = a.rowAt(pos)
			} else {
				a.hover = -1
			}
		case pointer.Leave:
			a.hover = -1
		case pointer.Scroll:
			a.scrollBy(pe.Scroll.Y)
		}
	}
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

// scrollBy scrolls the list by a pixel amount (positive = down).
func (a *App) scrollBy(dy float32) {
	rowH := float32(a.geom.rowH)
	if rowH <= 0 {
		return
	}
	a.scrollPx += dy * 3
	shift := int(a.scrollPx / rowH)
	if shift == 0 {
		return
	}
	a.scrollPx -= float32(shift) * rowH
	a.scroll += shift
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

// ensureVisible scrolls the list so the cursor is on screen.
func (a *App) ensureVisible() {
	a.clampScroll()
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
