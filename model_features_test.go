package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Vanielsosu/tablonch/internal/core"
)

func TestCategoryFilterChips(t *testing.T) {
	entries := []Entry{
		{Name: "Firefox", Exec: "firefox", Kind: core.KindApp},
		{Name: "Obsidian", Exec: "/home/u/AppImages/Obsidian.AppImage", Path: "/home/u/AppImages/Obsidian.AppImage", Kind: core.KindAppImage},
		{Name: "My Script", Exec: "/home/u/bin/script.sh", Kind: core.KindCustom},
	}
	for i := range entries {
		entries[i].Prepare()
	}

	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	store := core.NewFrecencyStore(filepath.Join(t.TempDir(), "frecency.json"))
	store.Record("firefox", now)

	m := model{
		all:      entries,
		filtered: entries,
		msg:      messagesFor("en"),
		cfg:      defaultConfig(),
		frecency: store,
		nowFunc:  func() time.Time { return now },
	}
	m.setBinNames([]string{"git", "ls", "vim"})
	m.refilter()

	// All: 3 entries, Firefox first due to frecency.
	if len(m.filtered) != 3 || m.filtered[0].Name != "Firefox" {
		t.Fatalf("All filtered = %+v", m.filtered)
	}

	// Frequent: only Firefox.
	m.SetCategory(filterFrequent)
	if len(m.filtered) != 1 || m.filtered[0].Name != "Firefox" {
		t.Fatalf("Frequent filtered = %+v, want only Firefox", m.filtered)
	}

	// Apps: Firefox and custom entry (not AppImage).
	m.SetCategory(filterApps)
	if len(m.filtered) != 2 {
		t.Fatalf("Apps count = %d, want 2", len(m.filtered))
	}

	// Binaries: $PATH binaries loaded via setBinNames.
	m.SetCategory(filterBinaries)
	if len(m.filtered) != 3 || m.filtered[0].Kind != core.KindBinary {
		t.Fatalf("Binaries filtered = %+v, want 3 binaries", m.filtered)
	}

	// AppImages: only Obsidian.
	m.SetCategory(filterAppImages)
	if len(m.filtered) != 1 || m.filtered[0].Name != "Obsidian" {
		t.Fatalf("AppImages filtered = %+v, want Obsidian", m.filtered)
	}

	// Cycle wraps back to All.
	m.CycleCategory(false)
	if m.category != filterAll {
		t.Fatalf("CycleCategory wrap = %v, want filterAll", m.category)
	}
}

func TestCalculatorQuickMode(t *testing.T) {
	m := newTestModel()
	m.SetQuery("= 2 + 3 * 4")
	if len(m.filtered) != 1 || m.filtered[0].Kind != core.KindCalc {
		t.Fatalf("expected 1 calc entry, got %+v", m.filtered)
	}
	if m.filtered[0].Name != "= 14" || m.filtered[0].Exec != "14" {
		t.Fatalf("calc entry = %+v, want = 14", m.filtered[0])
	}
	if got := m.previewCommand(); !strings.Contains(got, "14") {
		t.Errorf("previewCommand = %q, want result 14", got)
	}

	// Enter copies result into query without closing launcher.
	m.run()
	if m.quitAfterRun {
		t.Error("calc Enter should not close launcher")
	}
	if m.filter != "14" {
		t.Errorf("filter after calc Enter = %q, want 14", m.filter)
	}
}

func TestTerminalQuickMode(t *testing.T) {
	m := newTestModel()
	m.cfg.Terminal = "kitty"
	m.SetQuery("! htop -d 10")
	if len(m.filtered) != 1 || m.filtered[0].Kind != core.KindTerminal {
		t.Fatalf("expected 1 terminal entry, got %+v", m.filtered)
	}
	if m.filtered[0].Exec != "htop -d 10" || m.filtered[0].Path != "kitty" {
		t.Fatalf("terminal entry = %+v", m.filtered[0])
	}
	if got := m.previewCommand(); !strings.Contains(got, "kitty") || !strings.Contains(got, "htop -d 10") {
		t.Errorf("previewCommand = %q", got)
	}
}

func TestFrecencyTieBreakInSearch(t *testing.T) {
	entries := []Entry{
		{Name: "Code Alpha", Exec: "code-alpha", Kind: core.KindApp},
		{Name: "Code Beta", Exec: "code-beta", Kind: core.KindApp},
	}
	for i := range entries {
		entries[i].Prepare()
	}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	store := core.NewFrecencyStore(filepath.Join(t.TempDir(), "frecency.json"))
	store.Record("code-beta", now)
	store.Record("code-beta", now)

	m := model{
		all:      entries,
		filtered: entries,
		msg:      messagesFor("en"),
		cfg:      defaultConfig(),
		frecency: store,
		nowFunc:  func() time.Time { return now },
	}
	m.SetQuery("code")
	if len(m.filtered) != 2 || m.filtered[0].Name != "Code Beta" {
		t.Fatalf("expected Code Beta first via frecency tie-break, got %+v", m.filtered)
	}
}
