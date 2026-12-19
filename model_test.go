package main

import (
	"strings"
	"testing"
)

// typeText simulates typing: every rune is appended to the query, exactly like
// the text editor forwarding its content to the model.
func typeText(m model, text string) model {
	m.SetQuery(m.filter + text)
	return m
}

// press runs key actions through the model API used by the Gio layer.
func press(m model, keys ...string) model {
	for _, k := range keys {
		switch k {
		case "tab":
			m.cycleTab(false)
		case "enter":
			m.run()
		case "down":
			m.MoveDown()
		case "up":
			m.MoveUp()
		case "pageup":
			m.MovePage(-1)
		case "pagedown":
			m.MovePage(1)
		case "home":
			m.MoveHome()
		case "end":
			m.MoveEnd()
		case "backspace":
			r := []rune(m.filter)
			if len(r) > 0 {
				m.SetQuery(string(r[:len(r)-1]))
			}
		default:
			m = typeText(m, k)
		}
	}
	return m
}

// initialModel builds the model with the default configuration (tests only).
func initialModel() model { return newModel(defaultConfig(), "") }

func newTestModel() model {
	m := initialModel()
	m.flagCache = map[string]flagResult{}
	m.loading = map[string]bool{}
	return m
}

func TestSetQueryLatinAndCyrillic(t *testing.T) {
	m := press(newTestModel(), "т", "е", "с", "т")
	if m.filter != "тест" {
		t.Fatalf("filter = %q", m.filter)
	}
	m = press(m, "backspace")
	if m.filter != "тес" {
		t.Fatalf("после backspace filter = %q (ожидалось корректное усечение UTF-8)", m.filter)
	}
}

func TestSetQueryReplacesWholeText(t *testing.T) {
	m := newTestModel()
	m.SetQuery("firefox")
	if m.filter != "firefox" {
		t.Fatalf("filter = %q", m.filter)
	}
	// Replacing the editor content (e.g. a paste) must not merge with the old text.
	m.SetQuery("kitty")
	if m.filter != "kitty" {
		t.Fatalf("filter = %q", m.filter)
	}
}

func TestTabBinCompletesFromLoadedList(t *testing.T) {
	m := newTestModel()
	m.setBinNames([]string{"fc-list", "firefox", "fish"})
	m.SetQuery("fir")

	m.cycleTab(false)
	if m.filter != "firefox" {
		t.Fatalf("filter = %q (ожидалось firefox)", m.filter)
	}
}

func TestTabBinBeforeListLoaded(t *testing.T) {
	m := newTestModel()
	m.SetQuery("fir")
	m.cycleTab(false)
	if m.message == "" {
		t.Fatal("ожидалось сообщение о фоновой загрузке списка бинарей")
	}
}

func TestTabFlagUsesCache(t *testing.T) {
	m := newTestModel()
	m.setBinNames([]string{"firefox"})
	m.flagCache["firefox"] = flagResult{flags: []string{"--help", "--version"}}
	m.SetQuery("firefox -")

	m.cycleTab(false)
	if m.filter != "firefox --help" {
		t.Fatalf("filter = %q (ожидалось firefox --help)", m.filter)
	}
	m.cycleTab(false)
	if m.filter != "firefox --version" {
		t.Fatalf("filter = %q (ожидалось firefox --version)", m.filter)
	}
}

// TestTabFlagIsAsync checks that the first Tab does not run man inside the
// update path but returns a command for background loading.
func TestTabFlagIsAsync(t *testing.T) {
	m := newTestModel()
	m.SetQuery("firefox -")
	cmd := m.cycleTab(false)
	if cmd != "firefox" {
		t.Fatalf("ожидалась фоновая команда чтения man для firefox, получено %q", cmd)
	}
	if m.filter != "firefox -" {
		t.Fatalf("filter не должен меняться до прихода флагов, получено %q", m.filter)
	}

	// Flags arrived: the first candidate is substituted.
	m.applyFlags(flagsLoadedMsg{cmd: "firefox", flags: []string{"--help"}})
	if m.filter != "firefox --help" {
		t.Fatalf("filter = %q", m.filter)
	}
}

// TestTabBinReverseCyclesBackwardsAndWraps checks Shift+Tab in the binary-name
// completion: it starts at the last candidate and wraps from 0 back to len-1.
func TestTabBinReverseCyclesBackwardsAndWraps(t *testing.T) {
	m := newTestModel()
	m.setBinNames([]string{"alpha", "beta", "gamma"})
	steps := []string{"gamma", "beta", "alpha", "gamma"}
	for i, want := range steps {
		m.cycleTab(true)
		if m.filter != want {
			t.Fatalf("step %d: filter = %q, want %q", i, m.filter, want)
		}
	}
}

// TestTabFlagReverseCyclesBackwards checks Shift+Tab with a warm flag cache.
func TestTabFlagReverseCyclesBackwards(t *testing.T) {
	m := newTestModel()
	m.flagCache["firefox"] = flagResult{flags: []string{"--help", "--version"}}
	m.SetQuery("firefox -")
	steps := []string{"firefox --version", "firefox --help", "firefox --version"}
	for i, want := range steps {
		m.cycleTab(true)
		if m.filter != want {
			t.Fatalf("step %d: filter = %q, want %q", i, m.filter, want)
		}
	}
}

// TestTabFlagReverseFirstCandidateAfterAsyncLoad checks that a Shift+Tab that
// starts the background man read selects the last candidate once flags arrive.
func TestTabFlagReverseFirstCandidateAfterAsyncLoad(t *testing.T) {
	m := newTestModel()
	m.SetQuery("firefox -")
	cmd := m.cycleTab(true)
	if cmd != "firefox" {
		t.Fatalf("expected background man read for firefox, got %q", cmd)
	}
	m.applyFlags(flagsLoadedMsg{cmd: "firefox", flags: []string{"--help", "--version"}})
	if m.filter != "firefox --version" {
		t.Fatalf("filter = %q, want the last flag after reverse completion", m.filter)
	}
}

func TestStaleFlagsDoNotTouchInput(t *testing.T) {
	m := newTestModel()
	m.SetQuery("firefox -")
	m.cycleTab(false)

	// The user already typed another command.
	m.SetQuery("kitty -")
	m.applyFlags(flagsLoadedMsg{cmd: "firefox", flags: []string{"--help"}})
	if m.filter != "kitty -" {
		t.Fatalf("устаревшие флаги переписали ввод: %q", m.filter)
	}
	if _, ok := m.flagCache["firefox"]; !ok {
		t.Fatal("флаги должны попасть в кеш, даже если не применены")
	}
}

func TestLaunchNotFound(t *testing.T) {
	err := launch("definitely-not-a-real-binary-xyz")
	if err == nil || !isNotFound(err) {
		t.Fatalf("ожидалась ошибка not found, получено %v", err)
	}
}

func TestNeedsShell(t *testing.T) {
	if needsShell("firefox") {
		t.Fatal("простая команда не требует шелла")
	}
	if !needsShell("mpv --script=a.lua file.mkv | cat") {
		t.Fatal("пайп требует шелла")
	}
}

func TestLooksEnglish(t *testing.T) {
	en := []string{"us", "English", "English (US)", "en"}
	ru := []string{"Russian", "ru", "Russian (Win)", ""}
	for _, s := range en {
		if !looksEnglish(s) {
			t.Errorf("looksEnglish(%q) = false", s)
		}
	}
	for _, s := range ru {
		if looksEnglish(s) {
			t.Errorf("looksEnglish(%q) = true", s)
		}
	}
}

func TestSetupLayoutDisabled(t *testing.T) {
	if fn := setupLayout(false, 0, false); fn != nil {
		t.Fatal("при enabled=false переключать раскладку нельзя")
	}
}

// fakeLayout is an in-memory layout backend for testing the switching logic.
type fakeLayout struct {
	layouts []string
	idx     int
	sets    int
}

func (f *fakeLayout) backend() *keyboardLayout {
	return &keyboardLayout{
		name: "fake",
		current: func() (string, bool) {
			return f.layouts[f.idx], true
		},
		set: func(i int) error {
			f.sets++
			if i >= 0 && i < len(f.layouts) {
				f.idx = i
			}
			return nil
		},
	}
}

func TestSwitchLayoutFromRussian(t *testing.T) {
	f := &fakeLayout{layouts: []string{"English (US)", "Russian"}, idx: 1}
	restore := switchLayout(f.backend(), 0, true)
	if f.idx != 0 {
		t.Fatalf("раскладка не переключилась на en: %v", f.layouts[f.idx])
	}
	if restore == nil {
		t.Fatal("ожидалась функция восстановления")
	}
	restore()
	if f.idx != 1 {
		t.Fatalf("раскладка не восстановлена: %v", f.layouts[f.idx])
	}
}

func TestSwitchLayoutAlreadyEnglish(t *testing.T) {
	f := &fakeLayout{layouts: []string{"English (US)", "Russian"}, idx: 0}
	if restore := switchLayout(f.backend(), 0, true); restore != nil {
		t.Fatal("восстанавливать нечего: раскладка уже en")
	}
	if f.sets != 0 {
		t.Fatalf("лишний вызов set: %d", f.sets)
	}
}

func TestSwitchLayoutNoRestore(t *testing.T) {
	f := &fakeLayout{layouts: []string{"English (US)", "Russian"}, idx: 1}
	if restore := switchLayout(f.backend(), 0, false); restore != nil {
		t.Fatal("без флага -restore-layout восстанавливать раскладку нельзя")
	}
	if f.idx != 0 {
		t.Fatal("раскладка должна быть переключена")
	}
}

// makeEntries builds entries for result-ordering tests.
func makeEntries(names ...[2]string) []Entry {
	out := make([]Entry, 0, len(names))
	for _, n := range names {
		e := Entry{Name: n[0], Exec: n[1]}
		e.prepare()
		out = append(out, e)
	}
	return out
}

func filteredNames(m model) []string {
	out := make([]string, len(m.filtered))
	for i, e := range m.filtered {
		out[i] = e.Name
	}
	return out
}

func TestSortByMatchKind(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"VS Code", "vscodium"},
		[2]string{"Codeblocks", "codeblocks"},
		[2]string{"Code", "code"},
	)
	m.SetQuery("code")

	want := []string{"Code", "Codeblocks", "VS Code"}
	got := filteredNames(m)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("порядок = %v, ожидался %v", got, want)
	}
}

func TestSortWordStartBeatsContains(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"XTerm", "xterm"},
		[2]string{"File Manager", "thunar"},
		[2]string{"Terminal", "kitty"},
	)
	m.SetQuery("term")

	want := []string{"Terminal", "XTerm"}
	got := filteredNames(m)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("порядок = %v, ожидался %v", got, want)
	}

	m.SetQuery("manager")
	if got := filteredNames(m); len(got) != 1 || got[0] != "File Manager" {
		t.Fatalf("порядок = %v", got)
	}
}

func TestSortExactBeatsPrefix(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Terminal Emulator", "kitty"},
		[2]string{"Terminal", "kitty2"},
	)
	m.SetQuery("terminal")

	got := filteredNames(m)
	if len(got) != 2 || got[0] != "Terminal" {
		t.Fatalf("порядок = %v, ожидался Terminal первым", got)
	}
}

func TestSortExecOnlyMatchGoesLast(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Zed", "env FOO=1 zed"},
		[2]string{"Files", "foo"},
	)
	m.SetQuery("foo")

	got := filteredNames(m)
	if len(got) != 2 || got[0] != "Files" || got[1] != "Zed" {
		t.Fatalf("порядок = %v, ожидались Files, Zed", got)
	}
}

func TestEmptyFilterKeepsOriginalOrder(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Zzz", "zzz"},
		[2]string{"Aaa", "aaa"},
	)
	m.refilter()

	if got := filteredNames(m); got[0] != "Zzz" || got[1] != "Aaa" {
		t.Fatalf("порядок без запроса изменён: %v", got)
	}
	if m.cursor != 0 {
		t.Fatalf("cursor = %d", m.cursor)
	}
}

func TestCursorResetsToBestMatch(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Terminal", "kitty"},
		[2]string{"XTerm", "xterm"},
	)
	m.SetQuery("term")
	m.cursor = 1

	m.SetQuery("termi") // запрос изменился
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, ожидался 0 (лучшее совпадение сверху)", m.cursor)
	}
	if len(m.filtered) == 0 || m.filtered[0].Name != "Terminal" {
		t.Fatalf("первым должен быть Terminal, получено %v", filteredNames(m))
	}
}

func TestRankMatchKinds(t *testing.T) {
	cases := []struct {
		query string
		name  string
		exec  string
		want  int
	}{
		{"code", "Code", "code", rankExact},
		{"code", "Codeblocks", "codeblocks", rankPrefix},
		{"code", "VS Code", "code", rankExact}, // полное совпадение по бинарю
		{"code", "VS Code", "vscodium", rankWordStart},
		{"term", "File Terminal", "x", rankWordStart},
		{"term", "XTerm", "xterm", rankContains},
	}
	for _, c := range cases {
		e := Entry{Name: c.name, Exec: c.exec}
		e.prepare()
		if got, _ := rankMatch(c.query, &e); got != c.want {
			t.Errorf("rankMatch(%q, %q/%q) = %d, ожидался %d", c.query, c.name, c.exec, got, c.want)
		}
	}
}

// TestCustomEntryKeywordsKeepExactRankAndFavorite checks that custom-entry
// keywords are searchable without breaking exact-name ranking and favorites.
func TestCustomEntryKeywordsKeepExactRankAndFavorite(t *testing.T) {
	cfg := defaultConfig()
	cfg.Favorites = []string{"My Tool"}
	cfg.Custom = []customEntry{{
		Name:     "My Tool",
		Command:  "mytool --flag",
		Keywords: []string{"alpha", "beta"},
	}}
	entries := appendCustomEntries(nil, cfg.Custom)
	m := modelWith(cfg, entries)

	m.filter = "my tool"
	m.refilter()
	if len(m.filtered) != 1 || m.filtered[0].Name != "My Tool" {
		t.Fatalf("exact-name query did not find the custom entry alone: %v", filteredNames(m))
	}
	if rank, _ := rankMatch("my tool", &m.filtered[0]); rank != rankExact {
		t.Errorf("exact name rank = %d, want rankExact", rank)
	}
	if !m.isFavorite(m.filtered[0]) {
		t.Error("custom entry with keywords must still be recognized as a favorite")
	}

	// Keywords remain searchable, but only at a lower tier than the name.
	m.filter = "alpha"
	m.refilter()
	if len(m.filtered) != 1 || m.filtered[0].Name != "My Tool" {
		t.Fatalf("keyword query did not find the custom entry: %v", filteredNames(m))
	}
	if rank, _ := rankMatch("alpha", &m.filtered[0]); rank >= rankPrefix {
		t.Errorf("keyword match rank = %d, must stay below rankPrefix", rank)
	}
}

func TestTabBinSelectsMatchingEntry(t *testing.T) {
	m := newTestModel()
	m.setBinNames([]string{"code", "code-insiders"})
	m.all = makeEntries(
		[2]string{"Code", "code-insiders"},          // имя совпадает с запросом → выше в списке
		[2]string{"VS Code", "code --unity-launch"}, // бинарь = кандидат Tab
	)
	m.filtered = m.all
	m.SetQuery("cod")

	m.cycleTab(false)

	if m.filter != "code" {
		t.Fatalf("filter = %q, ожидался code", m.filter)
	}
	if len(m.filtered) == 0 || m.filtered[m.cursor].Name != "VS Code" {
		t.Fatalf("выделен %q, ожидался VS Code", m.filtered[m.cursor].Name)
	}
	cmd, ok := m.target()
	if !ok || cmd != "code --unity-launch" {
		t.Fatalf("target = %q, ожидался запуск записи VS Code", cmd)
	}
}

func TestTabBinWithoutEntryKeepsText(t *testing.T) {
	m := newTestModel()
	m.setBinNames([]string{"zzz-note"})
	m.all = makeEntries([2]string{"Firefox", "firefox"})
	m.filtered = m.all
	m.SetQuery("zzz")

	m.cycleTab(false)

	if m.filter != "zzz-note" {
		t.Fatalf("filter = %q", m.filter)
	}
	cmd, ok := m.target()
	if !ok || cmd != "zzz-note" {
		t.Fatalf("target = %q, ожидался запуск введённого текста", cmd)
	}
}

func TestEnterRunsSelectedEntryWhenBareName(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries([2]string{"Firefox", "firefox --new-window %u"})
	m.filtered = m.all
	m.SetQuery("firefox")

	cmd, ok := m.target()
	if !ok || cmd != "firefox --new-window" {
		t.Fatalf("target = %q, ожидался запуск записи с аргументами", cmd)
	}
}

func TestEnterRunsTypedFlags(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries([2]string{"Firefox", "firefox --new-window %u"})
	m.filtered = m.all
	m.flagCache["firefox"] = flagResult{flags: []string{"--help"}}
	m.SetQuery("firefox -")

	m.cycleTab(false)
	if m.filter != "firefox --help" {
		t.Fatalf("filter = %q", m.filter)
	}
	cmd, ok := m.target()
	if !ok || cmd != "firefox --help" {
		t.Fatalf("target = %q, ожидался введённый текст с флагом", cmd)
	}
}

func TestEmptyFilterRunsSelectedEntry(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Firefox", "firefox --new-window %u"},
		[2]string{"Files", "nautilus"},
	)
	m.filtered = m.all
	m.SetQuery("")

	m.MoveDown()
	cmd, ok := m.target()
	if !ok || cmd != "nautilus" {
		t.Fatalf("target = %q, ожидался nautilus", cmd)
	}
}

func TestEnterOnEmptyListDoesNothing(t *testing.T) {
	m := newTestModel()
	m.all = nil
	m.filtered = nil
	m.SetQuery("")
	if _, ok := m.target(); ok {
		t.Fatal("при пустом списке запускать нечего")
	}
}

func navModel() model {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Firefox", "firefox %u"},
		[2]string{"Files", "nautilus"},
	)
	m.filtered = m.all
	m.SetQuery("f")
	return m
}

func TestNavigateThenEnterUsesSelectedEntry(t *testing.T) {
	m := press(navModel(), "down")
	if !m.navigated {
		t.Fatal("нажатие стрелки должно помечать ручной выбор")
	}
	if got := m.filtered[m.cursor].Name; got != "Files" {
		t.Fatalf("выделено %q, ожидался Files", got)
	}
	cmd, ok := m.target()
	if !ok || cmd != "nautilus" {
		t.Fatalf("target = %q, ожидался nautilus (выделенный пункт)", cmd)
	}
}

func TestTypingResetsManualSelection(t *testing.T) {
	m := press(navModel(), "down")
	m = press(m, "i")
	if m.navigated {
		t.Fatal("ввод должен сбрасывать ручной выбор")
	}
	if cmd, _ := m.target(); cmd != "fi" {
		t.Fatalf("target = %q, ожидался введённый текст fi", cmd)
	}
}

func TestTabResetsManualSelection(t *testing.T) {
	m := press(navModel(), "down")
	m.setBinNames([]string{"fish"})
	m.SetQuery("fi")
	m.MoveDown()
	m.cycleTab(false)
	if m.navigated {
		t.Fatal("Tab меняет запрос и должен сбрасывать ручной выбор")
	}
}

func TestNavigationWithoutSelectionFallsBackToText(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries([2]string{"Firefox", "firefox"})
	m.filtered = m.all
	m.SetQuery("zzz")
	m.MoveDown()
	if !m.navigated {
		t.Fatal("ожидался ручной выбор")
	}
	cmd, ok := m.target()
	if !ok || cmd != "zzz" {
		t.Fatalf("target = %q, ожидался введённый текст", cmd)
	}
}

func TestNoClosestSubstitutionAfterNavigation(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries([2]string{"Firefox", "firefox"})
	m.filtered = m.all
	m.SetQuery("zzz-nope")
	m.MoveDown()

	m.run()
	if m.quitAfterRun {
		t.Fatal("нечего запускать — выход не нужен")
	}
	if m.filter != "zzz-nope" {
		t.Fatalf("после листания подстановка не должна выполняться, filter = %q", m.filter)
	}
	if !strings.Contains(m.message, "not found") {
		t.Fatalf("message = %q", m.message)
	}
}

func TestSelectRowAndMovePageClamp(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"A", "a"},
		[2]string{"B", "b"},
		[2]string{"C", "c"},
	)
	m.filtered = m.all
	m.SetQuery("")

	if !m.SelectRow(2) {
		t.Fatal("SelectRow(2) должен выделить третью строку")
	}
	if m.cursor != 2 || !m.navigated {
		t.Fatalf("cursor = %d, navigated = %v", m.cursor, m.navigated)
	}
	if m.SelectRow(99) {
		t.Fatal("SelectRow с индексом вне списка должен вернуть false")
	}
	m.MovePage(100)
	if m.cursor != 2 {
		t.Fatalf("MovePage не ограничил курсор снизу: %d", m.cursor)
	}
	m.MovePage(-100)
	if m.cursor != 0 {
		t.Fatalf("MovePage не ограничил курсор сверху: %d", m.cursor)
	}
	m.MoveHome()
	m.MoveEnd()
	if m.cursor != 2 {
		t.Fatalf("MoveEnd: cursor = %d", m.cursor)
	}
}

func TestFavoritesPinnedBeforeOthers(t *testing.T) {
	m := newTestModel()
	m.all = makeEntries(
		[2]string{"Files", "nautilus"},
		[2]string{"Firefox", "firefox"},
		[2]string{"Kitty", "kitty"},
	)
	m.favorites = favoriteSet([]string{"Firefox"})
	m.refilter()
	if len(m.filtered) == 0 || m.filtered[0].Name != "Firefox" {
		t.Fatalf("первым должен быть избранный Firefox: %v", filteredNames(m))
	}
}
