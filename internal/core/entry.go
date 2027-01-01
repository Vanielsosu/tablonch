package core

import (
	"path/filepath"
	"strings"
)

// EntryKind classifies where a launcher entry originated.
type EntryKind uint8

const (
	KindApp EntryKind = iota
	KindAppImage
	KindBinary
	KindCustom
	KindCalc
	KindTerminal
)

// Entry represents a single launchable item in the launcher.
type Entry struct {
	Name string
	Exec string
	Path string
	Kind EntryKind

	// Icon is the value of the Icon= key of a .desktop file: an icon name
	// looked up in the icon theme, or an absolute path. Empty for entries that
	// have no icon of their own (PATH binaries, AppImages).
	Icon string

	// Precomputed search keys: filled during scanning so that strings.ToLower is
	// not called for every entry on every keystroke.
	nameLower     string
	execLower     string
	binLower      string
	keywordsLower string
}

// Prepare fills the precomputed lowercase search keys of an entry.
func (e *Entry) Prepare() {
	e.nameLower = strings.ToLower(e.Name)
	e.execLower = strings.ToLower(e.Exec)
	e.binLower = strings.ToLower(BinNameOf(e.Exec))
}

// SetKeywords stores lowercase search keywords for the entry.
func (e *Entry) SetKeywords(keywords []string) {
	if len(keywords) == 0 {
		e.keywordsLower = ""
		return
	}
	e.keywordsLower = strings.ToLower(strings.Join(keywords, " "))
}

// KeywordsLower returns the precomputed lowercase keywords string.
func (e *Entry) KeywordsLower() string {
	return e.keywordsLower
}

// LowerName returns the lowercase name, computing it lazily if needed.
func (e *Entry) LowerName() string {
	if e.nameLower == "" && e.Name != "" {
		e.nameLower = strings.ToLower(e.Name)
	}
	return e.nameLower
}

// LowerExec returns the lowercase exec command, computing it lazily if needed.
func (e *Entry) LowerExec() string {
	if e.execLower == "" && e.Exec != "" {
		e.execLower = strings.ToLower(e.Exec)
	}
	return e.execLower
}

// LowerBin returns the lowercase binary name, computing it lazily if needed.
func (e *Entry) LowerBin() string {
	if e.binLower == "" && e.Exec != "" {
		e.binLower = strings.ToLower(BinNameOf(e.Exec))
	}
	return e.binLower
}

// BinNameOf returns the executable name from an Exec line. For Flatpak it is
// the application ID: "flatpak run org.gnome.baobab" -> "org.gnome.baobab", so
// that search, Tab and Enter work with the application name, not "flatpak".
func BinNameOf(execLine string) string {
	cmd := CleanExec(execLine)
	fields := strings.Fields(cmd)
	if len(fields) > 2 && filepath.Base(fields[0]) == "flatpak" && fields[1] == "run" {
		for i := len(fields) - 1; i >= 2; i-- {
			if !strings.HasPrefix(fields[i], "-") {
				return fields[i]
			}
		}
	}
	head, _ := SplitHeadTail(cmd)
	base := filepath.Base(head)
	// For AppImage the "binary" is the file name without the suffix, so that Tab
	// and Enter work with the application name: myapp.appimage -> myapp.
	if strings.HasSuffix(strings.ToLower(base), ".appimage") {
		base = base[:len(base)-len(".appimage")]
	}
	return base
}

// SplitHeadTail splits s at the first whitespace into head and tail.
func SplitHeadTail(s string) (string, string) {
	i := strings.IndexAny(s, " \t")
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}

// Match tiers, from worst to best.
const (
	RankNone      = iota // match only in the full Exec line
	RankContains         // query appears in the middle of the name/binary
	RankWordStart        // query starts at a word boundary
	RankPrefix           // query is a prefix of the name/binary
	RankExact            // exact match
)

// NoPos is the sentinel position when no match index exists.
const NoPos = 1 << 30

// MatchHit is a matched entry together with its match score and frecency.
type MatchHit struct {
	Entry    Entry
	Rank     int
	Pos      int
	Frecency float64
}

// RankMatch returns the match tier and the position of the first occurrence of
// the query in the name or the binary name (both already lowercase).
func RankMatch(q string, e *Entry) (rank, pos int) {
	pos = NoPos
	check := func(s string) {
		i := strings.Index(s, q)
		if i < 0 {
			return
		}
		r := RankContains
		switch {
		case i == 0 && len(s) == len(q):
			r = RankExact
		case i == 0:
			r = RankPrefix
		case IsWordStart(s, i):
			r = RankWordStart
		}
		if r > rank {
			rank, pos = r, i
		} else if r == rank && i < pos {
			pos = i
		}
	}
	check(e.LowerName())
	check(e.LowerBin())
	// Keywords are a lower tier than the name and binary: they can raise a
	// generic match to RankWordStart but must never beat a name match.
	if s := e.keywordsLower; s != "" {
		if i := strings.Index(s, q); i >= 0 {
			r := RankWordStart
			if r > rank || (r == rank && i < pos) {
				rank, pos = r, i
			}
		}
	}
	return rank, pos
}

// IsWordStart reports whether a word starts at index i: "file manager",
// "gnome-terminal", "org.gnome.Nautilus" and so on.
func IsWordStart(s string, i int) bool {
	if i <= 0 || i >= len(s) {
		return false
	}
	switch s[i-1] {
	case ' ', '\t', '-', '_', '.', '/', '(', '[', '{', ':', ',', '+', '&', '\'':
		return true
	}
	return false
}

// FindClosestDesktop finds the closest matching entry for a mistyped command.
func FindClosestDesktop(query string, entries []Entry) (Entry, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return Entry{}, false
	}
	best := -1
	bestEntry := Entry{}
	for _, e := range entries {
		score := MatchScore(q, e)
		if score > best {
			best = score
			bestEntry = e
		}
	}
	if best < 2 {
		return Entry{}, false
	}
	return bestEntry, true
}

// MatchScore scores how closely e matches a lowercase query q.
func MatchScore(q string, e Entry) int {
	name := e.LowerName()
	binName := e.LowerBin()

	score := 0
	if strings.Contains(name, q) {
		score += 4
	}
	if binName == q {
		score += 6
	} else if strings.Contains(binName, q) {
		score += 4
	}
	if strings.HasPrefix(name, q) || strings.HasPrefix(binName, q) {
		score += 3
	}

	d1 := Levenshtein(q, name)
	d2 := Levenshtein(q, binName)
	d := d1
	if d2 < d {
		d = d2
	}
	switch {
	case d == 0:
		score += 8
	case d == 1:
		score += 5
	case d == 2:
		score += 3
	case d == 3:
		score += 1
	}
	return score
}

// Levenshtein computes the rune-level edit distance between a and b.
func Levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := 0; j <= len(rb); j++ {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			m := prev[j] + 1
			if cur[j-1]+1 < m {
				m = cur[j-1] + 1
			}
			if prev[j-1]+cost < m {
				m = prev[j-1] + cost
			}
			cur[j] = m
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
