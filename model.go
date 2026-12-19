package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// ---------------------------------------------------------------------------
// The launcher model.
//
// model owns all state and behavior of the launcher: the entry list, ranking,
// Tab completion, the async man flag cache and launching. It contains no GUI
// code, so it is exercised by plain unit tests; the Gio layer in app.go/ui.go
// only renders it and feeds it events.
// ---------------------------------------------------------------------------

type tabMode int

const (
	tabNone tabMode = iota
	tabBin
	tabFlag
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
	all       []Entry
	filtered  []Entry
	binNames  []string
	binLower  []string // binNames in lowercase: Tab does not call ToLower on every keystroke
	binsReady bool     // the binary list has been loaded in the background
	filter    string
	cursor    int
	message   string

	// cfg and msg come from the configuration file.
	cfg       config
	msg       messages
	favorites map[string]bool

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

// appendAppImages adds AppImages that have no .desktop entry yet
// (integrators such as Gear Lever do not create one immediately).
//
// A duplicate is detected in two ways: .desktop already launches this exact
// path, or .desktop launches an AppImage with the same application name. The
// second case matters when the integrated copy has a different file name.
func appendAppImages(entries []Entry) []Entry {
	known := make(map[string]struct{}, len(entries))
	for i := range entries {
		path, ok := appImagePathFromExec(entries[i].Exec)
		if !ok {
			continue
		}
		// A broken integration (deleted file) must not hide a working AppImage.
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
			if strings.Contains(entries[i].lowerExec(), key) {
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
// Keywords are stored separately from the name, so they remain searchable
// without breaking exact-name ranking or favorites.
func appendCustomEntries(entries []Entry, custom []customEntry) []Entry {
	for _, c := range custom {
		e := Entry{Name: c.Name, Exec: c.Command}
		e.prepare()
		if len(c.Keywords) > 0 {
			e.keywordsLower = strings.ToLower(strings.Join(c.Keywords, " "))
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
	for i, n := range names {
		m.binLower[i] = strings.ToLower(n)
	}
	m.binsReady = true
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

// refilter rebuilds the result list for the current query.
//
// While the query is empty the order is the original one (as in the .desktop
// directories). As soon as something is typed, results are ranked by match
// quality: exact match, then a match at the start of the name/binary, then at a
// word start, then a substring. Within one tier results are ordered by match
// position and the original order breaks ties.
func (m *model) refilter() {
	// The query changed — manual arrow-key selection no longer applies.
	m.navigated = false
	if m.filter == "" {
		m.filtered = m.all
		m.pinFavorites()
		m.cursor = 0
		return
	}

	q := strings.ToLower(m.filter)
	hits := make([]matchHit, 0, 32)
	for i := range m.all {
		e := &m.all[i]
		name := e.lowerName()
		exec := e.lowerExec()
		if !strings.Contains(name, q) && !strings.Contains(exec, q) && !strings.Contains(e.keywordsLower, q) {
			continue
		}
		rank, pos := rankMatch(q, e)
		hits = append(hits, matchHit{entry: *e, rank: rank, pos: pos})
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank > hits[j].rank
		}
		return hits[i].pos < hits[j].pos
	})

	out := make([]Entry, len(hits))
	for i := range hits {
		out[i] = hits[i].entry
	}
	m.filtered = out
	m.pinFavorites()
	// The best match is always on top, so the cursor moves onto it.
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
	// The substituted candidate also becomes the highlighted list entry.
	m.selectByBinName(m.filter)
}

// cycleFlag completes flags from man (the mandb index).
//
// The first Tab queues the man read and releases the UI immediately: man used to
// run directly in the update loop and froze the window for 20–200 ms. Repeated
// Tab while loading adds nothing, and with a warm cache it is instant.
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

	// The user already typed another command — the cache is updated, the screen is left alone.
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

// selectByBinName highlights the entry whose binary matches the name: after Tab
// the substituted candidate becomes the selected item, not just text.
func (m *model) selectByBinName(name string) bool {
	if name == "" || len(m.filtered) == 0 {
		return false
	}
	want := strings.ToLower(strings.TrimSpace(name))
	for i := range m.filtered {
		if m.filtered[i].lowerBin() == want {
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
//
// If the line is only the program name matching the binary name of the selected
// entry, the whole entry is launched — with its .desktop arguments (for example
// "firefox" → "firefox --new-window"). As soon as the line contains arguments
// or flags, exactly what was typed is launched.
func (m *model) target() (string, bool) {
	line := strings.TrimSpace(m.filter)
	sel := m.selected()

	// The list was scrolled with the arrows: launch exactly the highlighted item,
	// without substitutions based on the text. If nothing is highlighted, the typed line stays.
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
	line, ok := m.target()
	if !ok {
		return
	}

	err := launch(line)
	if err == nil {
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
	return m.favorites[e.lowerName()] || m.favorites[e.lowerBin()]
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
