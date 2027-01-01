package core

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// AppImageDirs returns the directories that are searched for AppImage files.
func AppImageDirs() []string {
	dirs := []string{}
	seen := map[string]struct{}{}

	env := EnvFirst("TABLONCH_APPIMAGE_DIRS", "GOLAUNCHER_APPIMAGE_DIRS")
	if env != "" {
		for _, p := range strings.Split(env, string(filepath.ListSeparator)) {
			if p == "" || !filepath.IsAbs(p) {
				continue
			}
			if _, ok := seen[p]; !ok {
				dirs = append(dirs, p)
				seen[p] = struct{}{}
			}
		}
	}

	home, err := os.UserHomeDir()
	if err == nil {
		for _, sub := range []string{"AppImages", "Applications", "AppImage"} {
			p := filepath.Join(home, sub)
			if _, ok := seen[p]; !ok {
				dirs = append(dirs, p)
				seen[p] = struct{}{}
			}
		}
	}

	optEntries, err := os.ReadDir("/opt")
	if err == nil {
		for _, de := range optEntries {
			if !de.IsDir() {
				continue
			}
			p := filepath.Join("/opt", de.Name())
			if _, ok := seen[p]; !ok {
				dirs = append(dirs, p)
				seen[p] = struct{}{}
			}
		}
	}

	return dirs
}

// ScanAppImages collects discovered executable AppImages as launcher entries.
func ScanAppImages() []Entry {
	entries := []Entry{}
	seen := map[string]struct{}{}

	for _, dir := range AppImageDirs() {
		deList, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, de := range deList {
			name := de.Name()
			if !IsAppImageFile(name) {
				continue
			}
			fullPath := filepath.Join(dir, name)
			info, err := os.Stat(fullPath)
			if err != nil || info.IsDir() {
				continue
			}
			if info.Mode().Perm()&0o111 == 0 {
				continue
			}
			if _, ok := seen[fullPath]; ok {
				continue
			}
			e := Entry{Name: AppImageName(name), Exec: fullPath, Path: fullPath, Kind: KindAppImage}
			e.Prepare()
			entries = append(entries, e)
			seen[fullPath] = struct{}{}
		}
	}
	return entries
}

// IsAppImageFile reports whether the file name ends with .appimage (case-insensitive).
func IsAppImageFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".appimage")
}

// AppImageName turns an AppImage file name into a human-readable entry name.
func AppImageName(fileName string) string {
	if strings.HasSuffix(strings.ToLower(fileName), ".appimage") {
		fileName = fileName[:len(fileName)-len(".appimage")]
	}
	return strings.TrimSpace(fileName)
}

// AppImagePathFromExec extracts the AppImage path from an Exec line.
func AppImagePathFromExec(execLine string) (string, bool) {
	for _, f := range SplitExecArgs(CleanExec(execLine)) {
		f = strings.Trim(f, `'"`)
		if IsAppImageFile(f) {
			return f, true
		}
	}
	return "", false
}

// SplitExecArgs tokenizes an Exec line respecting quotes and backslash escapes.
func SplitExecArgs(s string) []string {
	var args []string
	var cur strings.Builder
	var quote rune
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t':
			if cur.Len() > 0 {
				args = append(args, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		args = append(args, cur.String())
	}
	return args
}

// AppIdentity returns the lowercase alphanumeric identity of an application name.
func AppIdentity(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
