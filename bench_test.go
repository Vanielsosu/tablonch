package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseDesktopFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "app.desktop")
	content := `[Desktop Entry]
Name=Firefox
Exec=firefox %u
NoDisplay=false
`
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	e, ok := parseDesktopFile(p)
	if !ok {
		t.Fatal("ожидался разбор файла")
	}
	if e.Name != "Firefox" {
		t.Fatalf("Name = %q", e.Name)
	}
	if got := cleanExec(e.Exec); got != "firefox" {
		t.Fatalf("cleanExec = %q", got)
	}
}

func TestParseDesktopFileHidden(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "hidden.desktop")
	content := "[Desktop Entry]\nName=X\nExec=x\nHidden=true\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := parseDesktopFile(p); ok {
		t.Fatal("Hidden=true должен отбрасывать запись")
	}
}

func TestLevenshtein(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"abc", "", 3},
		{"firefox", "firefox", 0},
		{"firefox", "firefx", 1},
		{"kitty", "kittz", 1},
	}
	for _, c := range cases {
		if got := levenshtein(c.a, c.b); got != c.want {
			t.Errorf("levenshtein(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func BenchmarkScanDesktopFiles(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if n := len(scanDesktopFiles()); n == 0 {
			b.Fatal("пустой список .desktop")
		}
	}
}

func BenchmarkScanPathBinaries(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if n := len(scanPathBinaries(nil)); n == 0 {
			b.Fatal("пустой список бинарей")
		}
	}
}

func BenchmarkInitialModel(b *testing.B) {
	for i := 0; i < b.N; i++ {
		m := initialModel()
		if len(m.all) == 0 {
			b.Fatal("пустой список записей")
		}
	}
}

// BenchmarkRefilter measures rebuilding the result list for a new query, which
// is the only work a keystroke triggers in the model.
func BenchmarkRefilter(b *testing.B) {
	m := initialModel()
	queries := []string{"f", "fi", "fir", "fire", "firef", "firefox", "term", "k"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.SetQuery(queries[i%len(queries)])
	}
}

// BenchmarkTyping simulates typing one character at a time: append a rune and
// re-filter. This is the hot path for the search field.
func BenchmarkTyping(b *testing.B) {
	m := initialModel()
	prefix := []string{"f", "i", "r", "e", "f", "o", "x"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.SetQuery(prefix[i%len(prefix)])
		if i%len(prefix) == len(prefix)-1 {
			m.SetQuery("")
		}
	}
}

// BenchmarkKeystrokeNavigation measures the cost of moving the highlight, which
// must not re-filter anything.
func BenchmarkKeystrokeNavigation(b *testing.B) {
	m := initialModel()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			m.MoveDown()
		} else {
			m.MoveUp()
		}
	}
}

// BenchmarkTabBinCompletion measures Tab completion for a single word.
func BenchmarkTabBinCompletion(b *testing.B) {
	m := initialModel()
	m.setBinNames(scanBinNames(nil))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.SetQuery("fir")
		m.cycleTab()
	}
}

// BenchmarkLaunch measures launching a trivial process. It used to take ~300 ms
// (launch waited on a timer); now ~1 ms (fork+exec only).
func BenchmarkLaunch(b *testing.B) {
	for i := 0; i < b.N; i++ {
		// "sleep 2" behaves like a normal GUI app: it outlives the 300 ms threshold.
		if err := launch("sleep 2"); err != nil {
			b.Fatal(err)
		}
	}
}
