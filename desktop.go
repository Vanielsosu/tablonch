package main

import "github.com/Vanielsosu/tablonch/internal/core"

// Entry and ranking types are shared with golauncher via internal/core.
type Entry = core.Entry
type matchHit = core.MatchHit

const (
	rankNone      = core.RankNone
	rankContains  = core.RankContains
	rankWordStart = core.RankWordStart
	rankPrefix    = core.RankPrefix
	rankExact     = core.RankExact
	noPos         = core.NoPos
)

func binNameOf(execLine string) string           { return core.BinNameOf(execLine) }
func desktopDirs() []string                      { return core.DesktopDirs() }
func scanDesktopFiles() []Entry                  { return core.ScanDesktopFiles() }
func parseDesktopFile(path string) (Entry, bool) { return core.ParseDesktopFile(path) }
func pathBinDirs(extra []string) []string        { return core.PathBinDirs(extra) }
func scanPathBinaries(extra []string) []string   { return core.ScanPathBinaries(extra) }
func splitHeadTail(s string) (string, string)    { return core.SplitHeadTail(s) }
func manAvailable() bool                         { return core.ManAvailable() }
func flagsFromMan(cmd string) ([]string, bool)   { return core.FlagsFromMan(cmd) }
func findClosestDesktop(q string, e []Entry) (Entry, bool) {
	return core.FindClosestDesktop(q, e)
}
func matchScore(q string, e Entry) int        { return core.MatchScore(q, e) }
func rankMatch(q string, e *Entry) (int, int) { return core.RankMatch(q, e) }
func isWordStart(s string, i int) bool        { return core.IsWordStart(s, i) }
func levenshtein(a, b string) int             { return core.Levenshtein(a, b) }
