package main

import (
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// ---------------------------------------------------------------------------
// Geometry and drawing.
//
// The launcher is a small, fixed-window interface, so the layout is computed
// with plain rectangles instead of Gio's flex layouts: the measured geometry is
// reused by the input code (row hit-testing, scroll clamping), which keeps the
// event handling trivial.
// ---------------------------------------------------------------------------

// geometry is what the layout measured this frame.
type geometry struct {
	title     image.Rectangle
	search    image.Rectangle
	editor    image.Rectangle
	chips     image.Rectangle
	chipRects [filterCategoryCount]image.Rectangle
	list      image.Rectangle
	message   image.Rectangle
	hints     image.Rectangle

	// scrollbar is the track of the list scrollbar; scrollThumb is the
	// draggable thumb inside it. Both are empty when the list does not scroll.
	scrollbar   image.Rectangle
	scrollThumb image.Rectangle

	rowH       int
	rows       int
	lineH      int
	listTop    int
	rowsBottom int
}

// lineHeight estimates the height of one text line of the given size.
func lineHeight(gtx layout.Context, size unit.Sp) int {
	h := gtx.Sp(size) * 14 / 10
	if h < 1 {
		h = 1
	}
	return h
}

// fillRect fills a rectangle with a solid color.
func fillRect(gtx layout.Context, r image.Rectangle, col color.NRGBA) {
	if r.Empty() || col.A == 0 {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)
}

// fillRoundRect fills a rounded rectangle with a solid color.
func fillRoundRect(gtx layout.Context, r image.Rectangle, radius int, col color.NRGBA) {
	if r.Empty() || col.A == 0 {
		return
	}
	if radius < 1 {
		fillRect(gtx, r, col)
		return
	}
	defer clip.UniformRRect(r, radius).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)
}

// drawPanel draws a framed panel: a border color rounded rectangle with a
// filled rounded rectangle inside it.
func drawPanel(gtx layout.Context, r image.Rectangle, radius, width int, border, fill color.NRGBA) {
	if r.Empty() {
		return
	}
	if width <= 0 {
		fillRoundRect(gtx, r, radius, fill)
		return
	}
	fillRoundRect(gtx, r, radius, border)
	inner := r.Inset(width)
	if inner.Empty() {
		return
	}
	r2 := radius - width
	if r2 < 0 {
		r2 = 0
	}
	fillRoundRect(gtx, inner, r2, fill)
}

// drawText draws one line of text clipped to area, vertically centered in it.
func (a *App) drawText(gtx layout.Context, txt string, size unit.Sp, col color.NRGBA, face font.Font, area image.Rectangle, align text.Alignment) {
	if txt == "" || area.Empty() {
		return
	}
	h := lineHeight(gtx, size)
	y := area.Min.Y + (area.Dy()-h)/2
	if y < area.Min.Y {
		y = area.Min.Y
	}
	defer clip.Rect(area).Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(area.Min.X, y)).Push(gtx.Ops).Pop()

	lbl := material.Label(a.mat, size, txt)
	lbl.Color = col
	lbl.Font = face
	lbl.MaxLines = 1
	lbl.Truncator = "…"
	lbl.Alignment = align

	sub := gtx
	sub.Constraints = layout.Constraints{Max: image.Pt(area.Dx(), h)}
	lbl.Layout(sub)
}

// face returns the font of the interface, optionally bold.
func (a *App) face(bold bool) font.Font {
	f := font.Font{Typeface: font.Typeface(a.th.Fonts.Family)}
	if bold {
		f.Weight = font.Bold
	}
	return f
}

// layout draws the whole window and returns the measured geometry.
func (a *App) layout(gtx layout.Context) geometry {
	th := a.th
	a.geom = geometry{}
	g := &a.geom

	// Window background.
	paint.Fill(gtx.Ops, th.Bg)

	max := gtx.Constraints.Max
	pad := gtx.Dp(unit.Dp(th.Indents.Window))
	if pad*2 >= max.X || pad*2 >= max.Y {
		pad = 0
	}
	content := image.Rect(pad, pad, max.X-pad, max.Y-pad)
	if content.Empty() {
		return *g
	}

	var (
		radius = gtx.Dp(unit.Dp(th.Frames.Radius))
		bw     = gtx.Dp(unit.Dp(th.Frames.Width))
		gap    = gtx.Dp(unit.Dp(th.Indents.Content))
	)
	if !th.Frames.Enabled || bw < 1 {
		bw = 0
	}
	g.lineH = lineHeight(gtx, th.Fonts.Size)
	titleLineH := lineHeight(gtx, th.Fonts.TitleSize)
	searchLineH := lineHeight(gtx, th.Fonts.SearchSize)
	hintLineH := lineHeight(gtx, th.Fonts.HintSize)
	vpad := gtx.Dp(unit.Dp(th.Indents.SearchVertical))
	hpad := gtx.Dp(unit.Dp(th.Indents.Search))

	x, y := content.Min.X, content.Min.Y
	w := content.Dx()

	// --- Title -----------------------------------------------------------------
	// The title is the configured string, "Tablonch" by default. It can be
	// hidden entirely with [theme.title] show = false.
	if th.Title.Show {
		h := titleLineH + 2*vpad
		r := image.Rect(x, y, x+w, y+h)
		if th.Title.Frame {
			drawPanel(gtx, r, radius, bw, th.BorderIdle, th.Panel)
		}
		inner := r.Inset(bw)
		a.drawText(gtx, th.Title.Text, th.Fonts.TitleSize, th.Fg, a.face(true),
			image.Rect(inner.Min.X+hpad, inner.Min.Y, inner.Max.X-hpad, inner.Max.Y), text.Start)
		g.title = r
		y = r.Max.Y + gap
	}

	// --- Search field ----------------------------------------------------------
	searchH := searchLineH + 2*vpad
	sr := image.Rect(x, y, x+w, y+searchH)
	a.drawSearch(gtx, sr, radius, bw, hpad)
	g.search = sr
	inner := sr.Inset(bw)
	g.editor = image.Rect(inner.Min.X+hpad, inner.Min.Y, inner.Max.X-hpad, inner.Max.Y)
	y = sr.Max.Y + gap

	// --- Compact Category Filter Chips -----------------------------------------
	chipH := hintLineH + gtx.Dp(unit.Dp(8))
	chipsRect := image.Rect(x, y, x+w, y+chipH)
	a.drawFilterChips(gtx, chipsRect, radius, bw)
	g.chips = chipsRect
	y = chipsRect.Max.Y + gap

	// --- Footer: hints and the message line ------------------------------------
	hintText := th.footerHint(a.m.msg)
	hintsH := 0
	if hintText != "" {
		hintsH = hintLineH + 2*vpad
	}
	msgText := a.m.message
	msgH := 0
	if msgText != "" {
		msgH = g.lineH + gap
	}
	bottom := content.Max.Y
	hintsRect := image.Rect(x, bottom-hintsH, x+w, bottom)
	messageRect := image.Rect(x, hintsRect.Min.Y-msgH, x+w, hintsRect.Min.Y)
	listBottom := messageRect.Min.Y - gap
	if listBottom > bottom {
		listBottom = bottom
	}

	// --- List ------------------------------------------------------------------
	lr := image.Rect(x, y, x+w, listBottom)
	g.list = lr
	a.drawList(gtx, lr, radius, bw, hpad, vpad)

	// --- Message and hints -----------------------------------------------------
	if msgText != "" {
		g.message = messageRect
		col := th.Hint
		if !strings.HasSuffix(strings.TrimSpace(msgText), "…") {
			col = th.Error
		}
		a.drawText(gtx, msgText, th.Fonts.Size, col, a.face(false), messageRect, text.Start)
	}
	if hintText != "" {
		g.hints = hintsRect
		if th.Hints.Frame {
			drawPanel(gtx, hintsRect, radius, bw, th.BorderIdle, th.Panel)
		}
		inner := hintsRect.Inset(bw)
		bar := image.Rect(inner.Min.X+hpad, inner.Min.Y, inner.Max.X-hpad, inner.Max.Y)
		preview := a.m.previewCommand()
		if preview != "" && bar.Dx() > gtx.Dp(unit.Dp(320)) {
			split := bar.Min.X + bar.Dx()*2/5
			prevRect := image.Rect(bar.Min.X, bar.Min.Y, split-gtx.Dp(unit.Dp(8)), bar.Max.Y)
			hintArea := image.Rect(split, bar.Min.Y, bar.Max.X, bar.Max.Y)
			a.drawText(gtx, "› "+preview, th.Fonts.HintSize, th.Fg, a.face(false), prevRect, text.Start)
			a.drawText(gtx, hintText, th.Fonts.HintSize, th.Hint, a.face(false), hintArea, text.End)
		} else {
			a.drawText(gtx, hintText, th.Fonts.HintSize, th.Hint, a.face(false), bar, text.Start)
		}
	}
	return *g
}

// drawSearch draws the framed search field and the text editor inside it.
func (a *App) drawSearch(gtx layout.Context, r image.Rectangle, radius, bw, hpad int) {
	th := a.th
	inner := r.Inset(bw)
	if th.Frames.Search {
		border := th.Accent
		if !a.focused {
			border = th.BorderIdle
		}
		drawPanel(gtx, r, radius, bw, border, th.Panel)
	} else {
		fillRoundRect(gtx, r, radius, th.Panel)
	}
	if inner.Empty() {
		return
	}

	// Text cursor over the text area.
	func() {
		defer clip.Rect(inner).Push(gtx.Ops).Pop()
		pointer.CursorText.Add(gtx.Ops)
	}()

	lineH := gtx.Sp(th.Fonts.SearchSize) * 14 / 10
	offY := inner.Min.Y + (inner.Dy()-lineH)/2
	if offY < inner.Min.Y {
		offY = inner.Min.Y
	}
	defer clip.Rect(inner).Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(inner.Min.X+hpad, offY)).Push(gtx.Ops).Pop()

	es := material.Editor(a.mat, &a.editor, th.searchHint(a.m.msg))
	es.Font = font.Font{Typeface: font.Typeface(th.Fonts.SearchFamily)}
	es.TextSize = th.Fonts.SearchSize
	es.Color = th.Fg
	es.HintColor = th.Hint
	es.SelectionColor = th.Selection

	sub := gtx
	sub.Constraints = layout.Constraints{Max: image.Pt(inner.Dx()-2*hpad, lineH)}
	es.Layout(sub)
}

// drawList draws the results panel with its rows, favorites, icons, scrollbar
// and empty state.
func (a *App) drawList(gtx layout.Context, r image.Rectangle, radius, bw, hpad, vpad int) {
	th := a.th
	if r.Empty() {
		return
	}
	if th.Frames.List {
		drawPanel(gtx, r, radius, bw, th.BorderIdle, th.Panel)
	}
	inner := r.Inset(bw)
	if inner.Empty() {
		return
	}

	g := &a.geom
	g.scrollbar = image.Rectangle{}
	g.scrollThumb = image.Rectangle{}

	// Row metrics: the icon column must fit inside the row height.
	g.rowH = g.lineH + 2*gtx.Dp(unit.Dp(th.Indents.RowVertical))
	iconPx := 0
	if th.Icons.Enabled {
		iconPx = gtx.Dp(unit.Dp(th.Icons.Size))
		if need := iconPx + 2*gtx.Dp(unit.Dp(3)); need > g.rowH {
			g.rowH = need
		}
	}
	if g.rowH < 1 {
		g.rowH = 1
	}

	// The scrollbar is applied first (inside the frame) and the rows are laid
	// out to the left of it, so text never runs under the thumb. The gutter is
	// only reserved when the list actually scrolls.
	barW := gtx.Dp(unit.Dp(6))
	if barW < 3 {
		barW = 3
	}
	gutter := gtx.Dp(unit.Dp(3))
	if gutter < 1 {
		gutter = 1
	}
	rowsArea := inner
	tentativeRows := rowsArea.Dy() / g.rowH
	if len(a.m.filtered) > tentativeRows && tentativeRows > 0 {
		g.scrollbar = image.Rect(inner.Max.X-barW-gutter, inner.Min.Y+gutter, inner.Max.X-gutter, inner.Max.Y-gutter)
		rowsArea.Max.X -= barW + gutter
	}
	g.rows = rowsArea.Dy() / g.rowH
	g.listTop = rowsArea.Min.Y
	g.rowsBottom = rowsArea.Max.Y

	// Register the pointer handler for the whole list frame. Without this
	// registration Gio never routes clicks, hover or wheel events to the app.
	func() {
		defer clip.Rect(inner).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &a.listTag)
		pointer.CursorPointer.Add(gtx.Ops)
	}()
	if !g.scrollbar.Empty() {
		func() {
			defer clip.Rect(g.scrollbar.Inset(-gtxPad)).Push(gtx.Ops).Pop()
			pointer.CursorGrab.Add(gtx.Ops)
		}()
	}

	if len(a.m.filtered) == 0 {
		txt := a.m.msg.NothingFound
		a.drawText(gtx, txt, th.Fonts.Size, th.Hint, a.face(false),
			image.Rect(inner.Min.X+hpad, inner.Min.Y, inner.Max.X-hpad, inner.Max.Y), text.Middle)
		return
	}

	// Clamp the scroll window. The displayed position is fractional during a
	// smooth scroll: start is the first (possibly partially visible) row and
	// off is how many pixels of it are scrolled above the list viewport.
	a.clampScroll()
	start := int(math.Floor(a.scroll))
	off := int(math.Floor((a.scroll - float64(start)) * float64(g.rowH)))
	if off < 0 {
		off = 0
	}
	if off >= g.rowH {
		off = 0
	}

	if g.rows > 0 {
		rowClip := clip.Rect(rowsArea).Push(gtx.Ops)
		for i := 0; i <= g.rows; i++ {
			idx := start + i
			if idx < 0 || idx >= len(a.m.filtered) {
				continue
			}
			e := a.m.filtered[idx]
			top := rowsArea.Min.Y + i*g.rowH - off
			rr := image.Rect(rowsArea.Min.X, top, rowsArea.Max.X, top+g.rowH)
			selected := idx == a.m.cursor
			padded := rr.Inset(1)

			switch {
			case selected:
				fillRoundRect(gtx, padded, radius, th.Selection)
				// Accent bar marks the active row even for low-contrast selections.
				bar := image.Rect(padded.Min.X, padded.Min.Y+2, padded.Min.X+gtx.Dp(unit.Dp(3)), padded.Max.Y-2)
				fillRoundRect(gtx, bar, 2, th.Accent)
			case idx == a.hover:
				fillRoundRect(gtx, padded, radius, th.rowHover())
			}

			nameCol := th.Fg
			secondCol := th.Hint
			if selected {
				nameCol = th.SelectionFg
				secondCol = th.SelectionFg
			}

			rowPad := gtx.Dp(unit.Dp(th.Indents.Row))
			if rowPad < 0 {
				rowPad = 0
			}
			left := rr.Min.X + gtx.Dp(unit.Dp(3)) + rowPad
			right := rr.Max.X - rowPad
			textArea := image.Rect(left, rr.Min.Y, right, rr.Max.Y)

			// Application icon, if enabled. The entry is drawn left of the name.
			if th.Icons.Enabled && iconPx > 0 {
				iconBox := image.Rect(left, rr.Min.Y+(rr.Dy()-iconPx)/2, left+iconPx, rr.Min.Y+(rr.Dy()-iconPx)/2+iconPx)
				a.drawEntryIcon(gtx, e, iconBox, selected)
				textArea.Min.X = iconBox.Max.X + gtx.Dp(unit.Dp(8))
			}

			// Actionable inline shortcut badges on the highlighted row.
			if selected && textArea.Dx() > gtx.Dp(unit.Dp(320)) {
				badgeGap := gtx.Dp(unit.Dp(6))
				badgeH := lineHeight(gtx, th.Fonts.HintSize) + gtx.Dp(unit.Dp(4))
				if badgeH > rr.Dy()-gtx.Dp(unit.Dp(4)) {
					badgeH = rr.Dy() - gtx.Dp(unit.Dp(4))
				}
				by := rr.Min.Y + (rr.Dy()-badgeH)/2
				badgeBg := mix(th.Selection, th.SelectionFg, 0.16)
				enterW := gtx.Dp(unit.Dp(46))
				enterRect := image.Rect(textArea.Max.X-enterW, by, textArea.Max.X, by+badgeH)
				fillRoundRect(gtx, enterRect, gtx.Dp(unit.Dp(4)), badgeBg)
				a.drawText(gtx, a.m.msg.BadgeEnter, th.Fonts.HintSize, th.SelectionFg, a.face(true), enterRect, text.Middle)
				textArea.Max.X = enterRect.Min.X - badgeGap

				if textArea.Dx() > gtx.Dp(unit.Dp(340)) {
					flagsW := gtx.Dp(unit.Dp(74))
					flagsRect := image.Rect(textArea.Max.X-flagsW, by, textArea.Max.X, by+badgeH)
					fillRoundRect(gtx, flagsRect, gtx.Dp(unit.Dp(4)), badgeBg)
					a.drawText(gtx, a.m.msg.BadgeFlags, th.Fonts.HintSize, th.SelectionFg, a.face(false), flagsRect, text.Middle)
					textArea.Max.X = flagsRect.Min.X - badgeGap
				}
			}

			// Binary/command on the right, dimmed, when there is room for it.
			cmd := cleanExec(e.Exec)
			if cmd != "" && textArea.Dx() > gtx.Dp(unit.Dp(200)) {
				secW := textArea.Dx() * 2 / 5
				sec := image.Rect(textArea.Max.X-secW, textArea.Min.Y, textArea.Max.X, textArea.Max.Y)
				a.drawText(gtx, cmd, th.Fonts.HintSize, secondCol, a.face(false), sec, text.End)
				textArea.Max.X = sec.Min.X - gtx.Dp(unit.Dp(8))
			}

			// Favorite marker: a subtle pin star on the left.
			if a.m.isFavorite(e) {
				starW := gtx.Dp(unit.Dp(14))
				col := th.Accent
				if selected {
					col = th.SelectionFg
				}
				starRect := image.Rect(textArea.Min.X, rr.Min.Y, textArea.Min.X+starW, rr.Max.Y)
				a.drawText(gtx, "★", th.Fonts.HintSize, col, a.face(false), starRect, text.Start)
				textArea.Min.X += starW + gtx.Dp(unit.Dp(2))
			}

			a.drawText(gtx, e.Name, th.Fonts.Size, nameCol, a.face(false), textArea, text.Start)
		}
		rowClip.Pop()
	}

	// Scrollbar: a rounded pill track on the right side of the panel, with a
	// thumb that can be dragged. It sits inside the frame with a gap, so it
	// never overlaps the border.
	if len(a.m.filtered) > g.rows && g.rows > 0 && !g.scrollbar.Empty() {
		track := g.scrollbar
		barW := track.Dx()
		fillRoundRect(gtx, track, barW/2, mix(th.Panel, th.Fg, 0.10))
		total := len(a.m.filtered)
		thumbH := track.Dy() * g.rows / total
		if thumbH < barW*2 {
			thumbH = barW * 2
		}
		maxScroll := float64(total - g.rows)
		off := 0
		if maxScroll > 0 {
			ratio := a.scroll / maxScroll
			if ratio < 0 {
				ratio = 0
			}
			if ratio > 1 {
				ratio = 1
			}
			off = int(math.Round(float64(track.Dy()-thumbH) * ratio))
		}
		thumb := image.Rect(track.Min.X, track.Min.Y+off, track.Max.X, track.Min.Y+off+thumbH)
		fillRoundRect(gtx, thumb, barW/2, th.Accent)
		g.scrollThumb = thumb
	}
}

// drawEntryIcon draws the application icon of one row. When the icon is not
// loaded yet (or the entry has none) a rounded monogram placeholder is drawn.
func (a *App) drawEntryIcon(gtx layout.Context, e Entry, box image.Rectangle, selected bool) {
	th := a.th
	if box.Empty() {
		return
	}
	name, ok := iconSource(e, th.Icons.Custom)
	if ok {
		px := box.Dx()
		key := iconKey{name: name, px: px}
		if img, found := a.icons.get(key); found {
			func() {
				defer clip.Rect(box).Push(gtx.Ops).Pop()
				defer op.Offset(box.Min).Push(gtx.Ops).Pop()
				sub := gtx
				sub.Constraints = layout.Constraints{Max: box.Size()}
				widget.Image{
					Src:      img.op,
					Fit:      widget.Contain,
					Position: layout.Center,
					Scale:    1.0 / gtx.Metric.PxPerDp,
				}.Layout(sub)
			}()
			return
		}
	}
	// Placeholder: a rounded square with the first letter of the entry.
	bg := mix(th.Panel, th.Fg, 0.10)
	fg := th.Fg
	if selected {
		bg = mix(th.Selection, th.SelectionFg, 0.18)
		fg = th.SelectionFg
	}
	rad := gtx.Dp(unit.Dp(4))
	fillRoundRect(gtx, box, rad, bg)
	letter := "?"
	if rs := []rune(strings.TrimSpace(e.Name)); len(rs) > 0 {
		letter = strings.ToUpper(string(rs[0]))
	}
	size := th.Fonts.Size
	a.drawText(gtx, letter, size, fg, a.face(true), box, text.Middle)
}

// drawFilterChips draws slim clickable category filter pills directly under
// the search field (All, Frequent, Apps, Binaries, AppImages).
func (a *App) drawFilterChips(gtx layout.Context, r image.Rectangle, radius, bw int) {
	if r.Empty() {
		return
	}
	th := a.th
	labels := a.m.categoryLabels()
	chipGap := gtx.Dp(unit.Dp(6))
	chipPadX := gtx.Dp(unit.Dp(10))
	pillRadius := r.Dy() / 2
	if radius > 0 && radius < pillRadius {
		pillRadius = radius
	}

	func() {
		defer clip.Rect(r).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &a.chipsTag)
		pointer.CursorPointer.Add(gtx.Ops)
	}()

	cx := r.Min.X
	for i := 0; i < int(filterCategoryCount); i++ {
		lbl := labels[i]
		// Estimate compact pill width from rune count and hint font size.
		w := len([]rune(lbl))*gtx.Sp(th.Fonts.HintSize)*6/10 + 2*chipPadX
		if minW := gtx.Dp(unit.Dp(40)); w < minW {
			w = minW
		}
		if cx+w > r.Max.X {
			w = r.Max.X - cx
		}
		if w <= 0 {
			a.geom.chipRects[i] = image.Rectangle{}
			continue
		}
		cr := image.Rect(cx, r.Min.Y, cx+w, r.Max.Y)
		a.geom.chipRects[i] = cr

		active := filterCategory(i) == a.m.category
		if active {
			fillRoundRect(gtx, cr, pillRadius, th.Accent)
			a.drawText(gtx, lbl, th.Fonts.HintSize, th.AccentText, a.face(true), cr, text.Middle)
		} else {
			drawPanel(gtx, cr, pillRadius, bw, th.BorderIdle, th.Panel)
			a.drawText(gtx, lbl, th.Fonts.HintSize, th.Hint, a.face(false), cr, text.Middle)
		}
		cx = cr.Max.X + chipGap
	}
}
