package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Vanielsosu/tablonch/internal/core"
)

// ---------------------------------------------------------------------------
// The launcher model.
//
// model owns all state and behavior of the launcher: the entry list, category
// filtering, frecency ranking, calculator/terminal quick modes, Tab completion,
// the async man flag cache and launching. It contains no GUI code, so it is
// exercised by plain unit tests; the Gio layer in app.go/ui.go only renders it
// and feeds it events.
// ---------------------------------------------------------------------------

type tabMode int

const (
	tabNone tabMode = iota
	tabBin
	tabFlag
)

// filterCategory selects which subset of entries is shown in the results list.
type filterCategory int

const (
	filterAll filterCategory = iota
	filterFrequent
	filterApps
	filterBinaries
	filterAppImages
	filterCategoryCount
)

// flagResult is the result of reading a man page: either flags or an error text.
type flagResult struct {
	flags []string
	err   string
}

// binNamesMsg comes from the background command with the $PATH binary list.
type binNamesMsg struct {
	names []string
}

// flagsLoadedMsg comes from the background command that reads a man page.
type flagsLoadedMsg struct {
	cmd    string
	flags  []string
	failed bool
}

type model struct {
	all        []Entry
	filtered   []Entry
	binNames   []string
	binLower   []string // binNames in lowercase: Tab does not call ToLower on every keystroke
	binEntries []Entry  // $PATH binaries surfaced when the Binaries filter is active
	binsReady  bool     // the binary list has been loaded in the background
	filter     string
	category   filterCategory
	cursor     int
	message    string

	// frequentCount is the number of leading entries in filtered that belong to
	// the frecency-ranked FREQUENT section (used by the UI to draw section cues).
	frequentCount int

	// cfg and msg come from the configuration file.
	cfg       config
	msg       messages
	favorites map[string]bool
	frecency  *core.FrecencyStore
	nowFunc   func() time.Time

	quitAfterRun bool

	// navigated means the list was scrolled with the arrow keys (or Home/End/PgUp/PgDn,
	// or the mouse) since the last query change. Enter then launches exactly the
	// highlighted entry, without fuzzy substitution based on the typed text.
	navigated bool

	tabMode      tabMode
	tabCmd       string
	tabPrefix    string
	tabCands     []string
	tabIndex     int
	tabReplaceAt int
	tabReverse   bool

	// Man flag cache: man runs once per command and in the background.
	flagCache map[string]flagResult
	loading   map[string]bool
}

func (m *model) now() time.Time {
	if m.nowFunc != nil {
		return m.nowFunc()
	}
	return time.Now()
}

// categoryLabels returns the localized chip labels in filterCategory order.
func (m *model) categoryLabels() [filterCategoryCount]string {
	return [filterCategoryCount]string{
		filterAll:       m.msg.FilterAll,
		filterFrequent:  m.msg.FilterFrequent,
		filterApps:      m.msg.FilterApps,
		filterBinaries:  m.msg.FilterBinaries,
		filterAppImages: m.msg.FilterAppImages,
	}
}

// SetCategory switches the active filter pill and rebuilds the result list.
func (m *model) SetCategory(cat filterCategory) {
	if cat < 0 || cat >= filterCategoryCount {
		return
	}
	if m.category == cat {
		return
	}
	m.category = cat
	m.refilter()
}

// CycleCategory advances (or reverses) through the filter pills, wrapping around.
func (m *model) CycleCategory(reverse bool) {
	next := stepIndex(int(m.category), int(filterCategoryCount), reverse)
	if next >= 0 {
		m.SetCategory(filterCategory(next))
	}
}

// appendAppImages adds AppImages that have no .desktop entry yet
// (integrators such as Gear Lever do not create one immediately).
func appendAppImages(entries []Entry) []Entry {
	known := make(map[string]struct{}, len(entries))
	for i := range entries {
		path, ok := appImagePathFromExec(entries[i].Exec)
		if !ok {
			continue
		}
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			continue
		}
		known[appIdentity(entries[i].Name)] = struct{}{}
		known[appIdentity(binNameOf(entries[i].Exec))] = struct{}{}
	}

	for _, img := range scanAppImages() {
		key := strings.ToLower(img.Path)
		dup := false
		for i := range entries {
			if strings.Contains(entries[i].LowerExec(), key) {
				dup = true
				break
			}
		}
		if !dup {
			if _, ok := known[appIdentity(img.Name)]; ok {
				dup = true
			}
		}
		if !dup {
			entries = append(entries, img)
		}
	}
	return entries
}

// appendCustomEntries adds user-defined entries from the configuration.
func appendCustomEntries(entries []Entry, custom []customEntry) []Entry {
	for _, c := range custom {
		e := Entry{Name: c.Name, Exec: c.Command, Kind: core.KindCustom}
		e.Prepare()
		if len(c.Keywords) > 0 {
			e.SetKeywords(c.Keywords)
		}
		entries = append(entries, e)
	}
	return entries
}

// favoriteSet builds the lookup used to pin entries to the top of the list.
func favoriteSet(items []string) map[string]bool {
	if len(items) == 0 {
		return nil
	}
	set := make(map[string]bool, len(items))
	for _, item := range items {
		if item = strings.ToLower(strings.TrimSpace(item)); item != "" {
			set[item] = true
		}
	}
	return set
}

// newModel builds the model from the configuration. cfgErr, when non-empty, is
// shown as a startup message: a broken config must not prevent the launcher
// from starting.
func newModel(cfg config, cfgErr string) model {
	all := appendCustomEntries(appendAppImages(scanDesktopFiles()), cfg.Custom)
	m := model{
		cfg:       cfg,
		msg:       messagesFor(cfg.Language),
		all:       all,
		filtered:  all,
		tabIndex:  -1,
		flagCache: make(map[string]flagResult),
		loading:   make(map[string]bool),
		favorites: favoriteSet(cfg.Favorites),
		frecency:  core.LoadFrecency(core.FrecencyPath()),
	}
	m.refilter()
	if cfgErr != "" {
		m.message = fmt.Sprintf(m.msg.ConfigError, cfgErr)
	}
	return m
}

// scanBinNames collects Tab candidates: $PATH binaries, extra directories from
// the configuration and AppImage names, sorted and deduplicated. It runs in the
// background so it never delays the first frame.
func scanBinNames(extraDirs []string) []string {
	names := scanPathBinaries(extraDirs)
	for _, img := range scanAppImages() {
		names = append(names, img.Name)
	}
	sort.Strings(names)
	uniq := names[:0]
	for i, n := range names {
		if i > 0 && n == names[i-1] {
			continue
		}
		uniq = append(uniq, n)
	}
	return uniq
}

func (m *model) setBinNames(names []string) {
	m.binNames = names
	m.binLower = make([]string, len(names))
	m.binEntries = make([]Entry, len(names))
	for i, n := range names {
		m.binLower[i] = strings.ToLower(n)
		e := Entry{Name: n, Exec: n, Kind: core.KindBinary}
		e.Prepare()
		m.binEntries[i] = e
	}
	m.binsReady = true
	if m.category == filterBinaries {
		m.refilter()
	}
}

// SetQuery replaces the whole query, e.g. after the text editor changed.
// It resets the manual selection and the Tab state, exactly like typing does.
func (m *model) SetQuery(q string) {
	if q == m.filter {
		return
	}
	m.filter = q
	m.refilter()
	m.resetTab()
}

// MoveUp moves the highlight one entry up and marks a manual selection.
func (m *model) MoveUp() {
	m.navigated = true
	if m.cursor > 0 {
		m.cursor--
	}
}

// MoveDown moves the highlight one entry down and marks a manual selection.
func (m *model) MoveDown() {
	m.navigated = true
	if m.cursor < len(m.filtered)-1 {
		m.cursor++
	}
}

// MovePage scrolls the highlight by delta entries (positive = down), clamped.
func (m *model) MovePage(delta int) {
	m.navigated = true
	m.cursor += delta
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

// MoveHome jumps to the first entry.
func (m *model) MoveHome() {
	m.navigated = true
	m.cursor = 0
}

// MoveEnd jumps to the last entry.
func (m *model) MoveEnd() {
	m.navigated = true
	if len(m.filtered) > 0 {
		m.cursor = len(m.filtered) - 1
	}
}

// SelectRow highlights the row with the given index (mouse click). Out-of-range
// indexes are ignored.
func (m *model) SelectRow(index int) bool {
	if index < 0 || index >= len(m.filtered) {
		return false
	}
	m.cursor = index
	m.navigated = true
	return true
}

// sourceEntries returns the pool of entries matching the active filter category.
func (m *model) sourceEntries(now time.Time) []Entry {
	switch m.category {
	case filterBinaries:
		return m.binEntries
	case filterApps:
		out := make([]Entry, 0, len(m.all))
		for _, e := range m.all {
			if e.Kind == core.KindApp || e.Kind == core.KindCustom {
				out = append(out, e)
			}
		}
		return out
	case filterAppImages:
		out := make([]Entry, 0, len(m.all))
		for _, e := range m.all {
			if e.Kind == core.KindAppImage || isAppImageEntry(e) {
				out = append(out, e)
			}
		}
		return out
	case filterFrequent:
		out := make([]Entry, 0, 16)
		for _, e := range m.all {
			if m.isFavorite(e) || m.frecencyScore(e, now) > 0 {
				out = append(out, e)
			}
		}
		return out
	default:
		return m.all
	}
}

func isAppImageEntry(e Entry) bool {
	if e.Kind == core.KindAppImage {
		return true
	}
	_, ok := appImagePathFromExec(e.Exec)
	return ok
}

func (m *model) frecencyScore(e Entry, now time.Time) float64 {
	if m.frecency == nil {
		return 0
	}
	return m.frecency.ScoreEntry(e, now)
}

// refilter rebuilds the result list for the current query and category.
//
// Special prefixes:
//   - "=" evaluates an inline arithmetic expression and displays the result.
//   - "!" prepares a shell command to execute in the user's preferred terminal.
func (m *model) refilter() {
	m.navigated = false
	m.frequentCount = 0
	trimmed := strings.TrimSpace(m.filter)

	// Calculator quick mode: "= <expr>"
	if strings.HasPrefix(trimmed, "=") {
		expr := strings.TrimSpace(trimmed[1:])
		if expr == "" {
			m.filtered = nil
			m.cursor = 0
			return
		}
		if _, formatted, err := core.EvalMath(expr); err == nil {
			e := Entry{
				Name: "= " + formatted,
				Exec: formatted,
				Path: expr,
				Kind: core.KindCalc,
			}
			e.Prepare()
			m.filtered = []Entry{e}
			m.message = ""
		} else {
			m.filtered = nil
			m.message = fmt.Sprintf(m.msg.Error, err.Error())
		}
		m.cursor = 0
		return
	}

	// Quick terminal command mode: "! <cmd>"
	if strings.HasPrefix(trimmed, "!") {
		cmd := strings.TrimSpace(trimmed[1:])
		if cmd == "" {
			m.filtered = nil
			m.cursor = 0
			return
		}
		term := core.DetectTerminal(m.cfg.Terminal)
		e := Entry{
			Name: "! " + cmd,
			Exec: cmd,
			Path: term,
			Kind: core.KindTerminal,
		}
		e.Prepare()
		m.filtered = []Entry{e}
		m.message = ""
		m.cursor = 0
		return
	}

	now := m.now()
	pool := m.sourceEntries(now)

	if m.filter == "" {
		out := append([]Entry(nil), pool...)
		// Surface frecency-ranked apps at the top (after pinned favorites).
		if m.frecency != nil && len(out) > 1 {
			freq := make([]matchHit, 0, 16)
			rest := make([]Entry, 0, len(out))
			for _, e := range out {
				score := m.frecencyScore(e, now)
				if score > 0 {
					freq = append(freq, matchHit{Entry: e, Frecency: score})
				} else {
					rest = append(rest, e)
				}
			}
			if len(freq) > 0 {
				sort.SliceStable(freq, func(i, j int) bool {
					return freq[i].Frecency > freq[j].Frecency
				})
				ordered := make([]Entry, 0, len(out))
				for _, h := range freq {
					ordered = append(ordered, h.Entry)
				}
				m.frequentCount = len(freq)
				out = append(ordered, rest...)
			}
		}
		m.filtered = out
		m.pinFavorites()
		if len(m.favorites) > 0 && m.frequentCount > 0 {
			// Count favorites that are also surfaced at the top alongside frequent items.
			favTop := 0
			for _, e := range m.filtered {
				if m.isFavorite(e) {
					favTop++
				} else {
					break
				}
			}
			if favTop > m.frequentCount {
				m.frequentCount = favTop
			}
		}
		m.cursor = 0
		return
	}

	q := strings.ToLower(m.filter)
	hits := make([]matchHit, 0, 32)
	for i := range pool {
		e := &pool[i]
		name := e.LowerName()
		exec := e.LowerExec()
		if !strings.Contains(name, q) && !strings.Contains(exec, q) && !strings.Contains(e.KeywordsLower(), q) {
			continue
		}
		rank, pos := rankMatch(q, e)
		hits = append(hits, matchHit{
			Entry:    *e,
			Rank:     rank,
			Pos:      pos,
			Frecency: m.frecencyScore(*e, now),
		})
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Rank != hits[j].Rank {
			return hits[i].Rank > hits[j].Rank
		}
		if hits[i].Frecency != hits[j].Frecency {
			return hits[i].Frecency > hits[j].Frecency
		}
		return hits[i].Pos < hits[j].Pos
	})

	out := make([]Entry, len(hits))
	for i := range hits {
		out[i] = hits[i].Entry
	}
	m.filtered = out
	m.pinFavorites()
	m.cursor = 0
}

func (m *model) ensureCaches() {
	if m.flagCache == nil {
		m.flagCache = make(map[string]flagResult)
	}
	if m.loading == nil {
		m.loading = make(map[string]bool)
	}
}

func (m *model) resetTab() {
	m.tabMode = tabNone
	m.tabCmd = ""
	m.tabPrefix = ""
	m.tabCands = nil
	m.tabIndex = -1
	m.tabReplaceAt = 0
	m.tabReverse = false
}

// stepIndex advances cur by one step in the range [0,n), wrapping around, or
// backwards when reverse is true. A negative cur starts from -1: forward goes
// to 0, reverse goes to n-1.
func stepIndex(cur, n int, reverse bool) int {
	if n <= 0 {
		return -1
	}
	if reverse {
		if cur < 0 {
			return n - 1
		}
		return (cur - 1 + n) % n
	}
	return (cur + 1) % n
}

// cycleTab handles the Tab key: with a single word it completes the binary
// name, with a command followed by arguments it completes man flags. reverse
// is true for Shift+Tab. When the man page has to be read, cycleTab returns
// the command name; the caller runs readFlags in the background and feeds the
// result back with applyFlags.
func (m *model) cycleTab(reverse bool) (loadCmd string) {
	if !strings.ContainsAny(m.filter, " \t") {
		m.cycleBin(reverse)
		return ""
	}
	return m.cycleFlag(reverse)
}

func (m *model) cycleBin(reverse bool) {
	if !m.binsReady {
		m.message = m.msg.LoadingBins
		return
	}
	if m.tabMode != tabBin {
		m.tabMode = tabBin
		m.tabPrefix = m.filter
		m.tabReplaceAt = 0
		lower := strings.ToLower(m.tabPrefix)
		m.tabCands = m.tabCands[:0]
		for i, name := range m.binNames {
			ln := ""
			if i < len(m.binLower) {
				ln = m.binLower[i]
			} else {
				ln = strings.ToLower(name)
			}
			if strings.HasPrefix(ln, lower) {
				m.tabCands = append(m.tabCands, name)
			}
		}
		m.tabIndex = -1
	}
	if len(m.tabCands) == 0 {
		return
	}
	m.tabIndex = stepIndex(m.tabIndex, len(m.tabCands), reverse)
	m.filter = m.tabCands[m.tabIndex]
	m.refilter()
	m.selectByBinName(m.filter)
}

func (m *model) cycleFlag(reverse bool) (loadCmd string) {
	head, _ := splitHeadTail(m.filter)
	lastSpace := strings.LastIndexAny(m.filter, " \t")
	replaceAt := lastSpace + 1

	if m.tabMode != tabFlag || m.tabCmd != head {
		m.ensureCaches()
		m.tabMode = tabFlag
		m.tabCmd = head
		m.tabReplaceAt = replaceAt
		m.tabPrefix = strings.ToLower(m.filter[replaceAt:])
		m.tabIndex = -1
		m.tabCands = m.tabCands[:0]
		m.tabReverse = reverse

		if !manAvailable() {
			m.message = fmt.Sprintf(m.msg.ManNotFound, head)
			return ""
		}

		if res, ok := m.flagCache[head]; ok {
			if res.err != "" {
				m.message = res.err
				return ""
			}
			m.buildFlagCands()
			if len(m.tabCands) == 0 {
				m.message = fmt.Sprintf(m.msg.NoFlags, m.tabPrefix, head)
				return ""
			}
			m.message = ""
			m.advanceFlag(reverse)
			return ""
		}

		if m.loading[head] {
			m.message = fmt.Sprintf(m.msg.LoadingFlags, head)
			return ""
		}
		m.loading[head] = true
		m.message = fmt.Sprintf(m.msg.LoadingFlags, head)
		return head
	}

	if len(m.tabCands) > 0 {
		m.advanceFlag(reverse)
	}
	return ""
}

// readFlags reads the man page of head. It is called from a goroutine.
func readFlags(head string) flagsLoadedMsg {
	flags, ok := flagsFromMan(head)
	if !ok {
		return flagsLoadedMsg{cmd: head, failed: true}
	}
	return flagsLoadedMsg{cmd: head, flags: flags}
}

func (m *model) applyFlags(msg flagsLoadedMsg) {
	m.ensureCaches()
	delete(m.loading, msg.cmd)
	if msg.failed {
		m.flagCache[msg.cmd] = flagResult{err: fmt.Sprintf(m.msg.ManFailed, msg.cmd, msg.cmd)}
	} else {
		m.flagCache[msg.cmd] = flagResult{flags: msg.flags}
	}

	if m.tabMode != tabFlag || m.tabCmd != msg.cmd {
		return
	}
	if msg.failed {
		m.message = fmt.Sprintf(m.msg.ManFailed, msg.cmd, msg.cmd)
		m.tabCands = m.tabCands[:0]
		m.tabIndex = -1
		return
	}

	m.buildFlagCands()
	if len(m.tabCands) == 0 {
		m.message = fmt.Sprintf(m.msg.NoFlags, m.tabPrefix, msg.cmd)
		return
	}
	m.message = ""
	m.tabIndex = -1
	m.advanceFlag(m.tabReverse)
}

func (m *model) buildFlagCands() {
	res := m.flagCache[m.tabCmd]
	m.tabCands = m.tabCands[:0]
	for _, f := range res.flags {
		if strings.HasPrefix(strings.ToLower(f), m.tabPrefix) {
			m.tabCands = append(m.tabCands, f)
		}
	}
}

func (m *model) advanceFlag(reverse bool) {
	if len(m.tabCands) == 0 || m.tabReplaceAt > len(m.filter) {
		return
	}
	m.tabIndex = stepIndex(m.tabIndex, len(m.tabCands), reverse)
	m.filter = m.filter[:m.tabReplaceAt] + m.tabCands[m.tabIndex]
	m.refilter()
	if m.tabCmd != "" {
		m.selectByBinName(m.tabCmd)
	}
}

// selectByBinName highlights the entry whose binary matches the name.
func (m *model) selectByBinName(name string) bool {
	if name == "" || len(m.filtered) == 0 {
		return false
	}
	want := strings.ToLower(strings.TrimSpace(name))
	for i := range m.filtered {
		if m.filtered[i].LowerBin() == want {
			m.cursor = i
			return true
		}
	}
	return false
}

// selected returns the entry under the cursor.
func (m *model) selected() *Entry {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return nil
	}
	return &m.filtered[m.cursor]
}

// previewCommand returns the resolved command preview for the bottom status bar.
func (m *model) previewCommand() string {
	sel := m.selected()
	if sel != nil {
		switch sel.Kind {
		case core.KindCalc:
			return fmt.Sprintf("%s: %s = %s", m.msg.CalcLabel, sel.Path, sel.Exec)
		case core.KindTerminal:
			return fmt.Sprintf("%s (%s): %s", m.msg.TermLabel, sel.Path, sel.Exec)
		}
	}
	if cmd, ok := m.target(); ok {
		return cmd
	}
	return ""
}

// bareBinName reports that the line is only the program name matching the
// binary name of the entry (no arguments or flags).
func bareBinName(line string, e *Entry) bool {
	if strings.ContainsAny(line, " \t") {
		return false
	}
	return strings.EqualFold(line, binNameOf(e.Exec))
}

// matchesEntry reports that the query names the entry itself: the program name
// or the entry name (custom entries are launched by their name too).
func matchesEntry(line string, e *Entry) bool {
	if strings.EqualFold(line, e.Name) {
		return true
	}
	return bareBinName(line, e)
}

// target decides what Enter should launch.
func (m *model) target() (string, bool) {
	line := strings.TrimSpace(m.filter)
	sel := m.selected()

	if sel != nil && (sel.Kind == core.KindCalc || sel.Kind == core.KindTerminal) {
		return sel.Exec, true
	}

	if m.navigated {
		if sel != nil {
			if cmd := cleanExec(sel.Exec); cmd != "" {
				return cmd, true
			}
		}
		if line == "" {
			return "", false
		}
		return line, true
	}

	if sel != nil && (line == "" || matchesEntry(line, sel)) {
		if cmd := cleanExec(sel.Exec); cmd != "" {
			return cmd, true
		}
	}
	if line == "" {
		return "", false
	}
	return line, true
}

// run launches the current target. quitAfterRun becomes true when a process was
// started, signalling the GUI that the window should close.
func (m *model) run() {
	sel := m.selected()
	if sel != nil && sel.Kind == core.KindCalc {
		m.filter = sel.Exec
		m.message = "= " + sel.Exec
		m.resetTab()
		return
	}
	if sel != nil && sel.Kind == core.KindTerminal {
		if err := core.LaunchInTerminal(sel.Exec, m.cfg.Terminal); err != nil {
			m.message = fmt.Sprintf(m.msg.Error, err.Error())
			return
		}
		m.quitAfterRun = true
		return
	}

	line, ok := m.target()
	if !ok {
		return
	}

	err := launch(line)
	if err == nil {
		if m.frecency != nil {
			key := line
			if sel != nil {
				key = core.KeyForEntry(*sel)
			}
			m.frecency.Record(key, m.now())
			_ = m.frecency.Save()
		}
		m.quitAfterRun = true
		return
	}

	if isNotFound(err) {
		if !m.navigated {
			if e, ok := findClosestDesktop(line, m.all); ok {
				m.filter = cleanExec(e.Exec)
				m.refilter()
				m.resetTab()
				m.message = fmt.Sprintf(m.msg.NotFoundClose, e.Name, cleanExec(e.Exec))
				return
			}
		}
		m.message = fmt.Sprintf(m.msg.NotFound, line)
		return
	}

	m.message = fmt.Sprintf(m.msg.Error, err.Error())
}

// isFavorite reports whether an entry is pinned to the top of the list, matching
// the application name, the binary name or a custom entry name.
func (m *model) isFavorite(e Entry) bool {
	if len(m.favorites) == 0 {
		return false
	}
	return m.favorites[e.LowerName()] || m.favorites[e.LowerBin()]
}

// pinFavorites moves favorite entries to the front, keeping the relative order
// of the rest.
func (m *model) pinFavorites() {
	if len(m.favorites) == 0 || len(m.filtered) < 2 {
		return
	}
	fav := make([]Entry, 0, len(m.filtered))
	rest := make([]Entry, 0, len(m.filtered))
	for _, e := range m.filtered {
		if m.isFavorite(e) {
			fav = append(fav, e)
		} else {
			rest = append(rest, e)
		}
	}
	m.filtered = append(fav, rest...)
}
