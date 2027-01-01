package core

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func TestEvalMath(t *testing.T) {
	cases := []struct {
		expr string
		want string
	}{
		{"2 + 2", "4"},
		{"2 + 3 * 4", "14"},
		{"(2 + 3) * 4", "20"},
		{"2 ^ 3 ^ 2", "512"},
		{"-5 + 12", "7"},
		{"10 / 4", "2.5"},
		{"17 % 5", "2"},
		{"sqrt(144)", "12"},
		{"abs(-42.5)", "42.5"},
		{"round(3.6)", "4"},
		{"floor(3.9)", "3"},
		{"ceil(3.1)", "4"},
		{"1e3 + 234", "1234"},
	}
	for _, tc := range cases {
		_, got, err := EvalMath(tc.expr)
		if err != nil {
			t.Errorf("EvalMath(%q) unexpected error: %v", tc.expr, err)
			continue
		}
		if got != tc.want {
			t.Errorf("EvalMath(%q) = %q, want %q", tc.expr, got, tc.want)
		}
	}

	if _, _, err := EvalMath("1 / 0"); err == nil {
		t.Error("expected division by zero error")
	}
	if _, _, err := EvalMath("2 + * 3"); err == nil {
		t.Error("expected syntax error")
	}
	if _, _, err := EvalMath(""); err == nil {
		t.Error("expected empty expression error")
	}
}

func TestFrecencyDecayAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tablonch", "frecency.json")
	store := NewFrecencyStore(path)

	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	store.Record("firefox", now)
	store.Record("firefox", now)
	store.Record("alacritty", now.Add(-7*24*time.Hour))

	if err := store.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded := LoadFrecency(path)
	ffScore := loaded.Score("firefox", now)
	if math.Abs(ffScore-2.0) > 1e-6 {
		t.Fatalf("firefox score = %f, want 2.0", ffScore)
	}
	alScore := loaded.Score("alacritty", now)
	if math.Abs(alScore-0.5) > 1e-3 {
		t.Fatalf("alacritty score after 1 half-life = %f, want ~0.5", alScore)
	}
	if ffScore <= alScore {
		t.Fatalf("recent frequent app (%f) should outrank older app (%f)", ffScore, alScore)
	}
}

func TestBuildTerminalCommand(t *testing.T) {
	term, args := BuildTerminalCommand("kitty", "htop")
	if term != "kitty" || len(args) != 3 || args[0] != "sh" || args[2] != "htop" {
		t.Fatalf("kitty args = %q %v", term, args)
	}
	term, args = BuildTerminalCommand("gnome-terminal", "ls -la")
	if term != "gnome-terminal" || len(args) != 4 || args[0] != "--" || args[3] != "ls -la" {
		t.Fatalf("gnome-terminal args = %q %v", term, args)
	}
	term, args = BuildTerminalCommand("alacritty", "top")
	if term != "alacritty" || len(args) != 4 || args[0] != "-e" || args[3] != "top" {
		t.Fatalf("alacritty args = %q %v", term, args)
	}
}

func TestRankMatchAndKeywords(t *testing.T) {
	e := Entry{Name: "Firefox", Exec: "firefox --new-window", Kind: KindApp}
	e.Prepare()
	e.SetKeywords([]string{"browser", "web"})

	if r, _ := RankMatch("firefox", &e); r != RankExact {
		t.Errorf("exact rank = %d, want %d", r, RankExact)
	}
	if r, _ := RankMatch("fire", &e); r != RankPrefix {
		t.Errorf("prefix rank = %d, want %d", r, RankPrefix)
	}
	if r, _ := RankMatch("browser", &e); r != RankWordStart {
		t.Errorf("keyword rank = %d, want %d", r, RankWordStart)
	}
}
