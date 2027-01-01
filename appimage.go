package main

import "github.com/Vanielsosu/tablonch/internal/core"

func appImageDirs() []string                       { return core.AppImageDirs() }
func scanAppImages() []Entry                       { return core.ScanAppImages() }
func isAppImageFile(name string) bool              { return core.IsAppImageFile(name) }
func appImageName(fileName string) string          { return core.AppImageName(fileName) }
func appImagePathFromExec(s string) (string, bool) { return core.AppImagePathFromExec(s) }
func splitExecArgs(s string) []string              { return core.SplitExecArgs(s) }
func appIdentity(name string) string               { return core.AppIdentity(name) }
