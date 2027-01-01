package main

import "github.com/Vanielsosu/tablonch/internal/core"

func cleanExec(raw string) string       { return core.CleanExec(raw) }
func sanitizeExec(cmd string) string    { return core.SanitizeExec(cmd) }
func isNotFound(err error) bool         { return core.IsNotFound(err) }
func needsShell(line string) bool       { return core.NeedsShell(line) }
func launch(line string) error          { return core.Launch(line) }
func isExecutableFile(path string) bool { return core.IsExecutableFile(path) }
