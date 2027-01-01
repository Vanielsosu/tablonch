package core

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// ExpandHome replaces a leading "~" with the user home directory.
func ExpandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, path[2:])
}

// EnvFirst returns the first non-empty environment variable among names.
func EnvFirst(names ...string) string {
	for _, name := range names {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}

// DesktopDirs returns the .desktop directories in priority order: user ones,
// then XDG_DATA_DIRS, then the Flatpak, Snap, and Nix exports.
func DesktopDirs() []string {
	var dirs []string
	seen := make(map[string]struct{}, 8)
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		dir = filepath.Clean(dir)
		if _, ok := seen[dir]; ok {
			return
		}
		seen[dir] = struct{}{}
		dirs = append(dirs, dir)
	}

	home, _ := os.UserHomeDir()
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	if dataHome != "" {
		add(filepath.Join(dataHome, "applications"))
	}

	dataDirs := filepath.SplitList(os.Getenv("XDG_DATA_DIRS"))
	if len(dataDirs) == 0 {
		dataDirs = []string{"/usr/local/share", "/usr/share"}
	}
	for _, dir := range dataDirs {
		add(filepath.Join(dir, "applications"))
	}

	// Flatpak: system-wide and per-user application export.
	add("/var/lib/flatpak/exports/share/applications")
	if home != "" {
		add(filepath.Join(home, ".local", "share", "flatpak", "exports", "share", "applications"))
	}

	// Snap and Nix (when installed).
	add("/var/lib/snapd/desktop/applications")
	if home != "" {
		add(filepath.Join(home, ".nix-profile", "share", "applications"))
	}
	add("/nix/var/nix/profiles/default/share/applications")

	// Classic paths, for unusual environments.
	if home != "" {
		add(filepath.Join(home, ".local", "share", "applications"))
	}
	add("/usr/local/share/applications")
	add("/usr/share/applications")
	return dirs
}

// ScanDesktopFiles discovers and parses all visible .desktop entries in parallel.
func ScanDesktopFiles() []Entry {
	dirs := DesktopDirs()

	var paths []string
	for _, dir := range dirs {
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		des, _ := f.ReadDir(-1)
		f.Close()
		for _, de := range des {
			if de.IsDir() || !strings.HasSuffix(de.Name(), ".desktop") {
				continue
			}
			paths = append(paths, filepath.Join(dir, de.Name()))
		}
	}
	if len(paths) == 0 {
		return nil
	}

	entries := make([]Entry, len(paths))
	ok := make([]bool, len(paths))

	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers > len(paths) {
		workers = len(paths)
	}

	idx := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range idx {
				entries[i], ok[i] = ParseDesktopFile(paths[i])
			}
		}()
	}
	for i := range paths {
		idx <- i
	}
	close(idx)
	wg.Wait()

	out := make([]Entry, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for i, e := range entries {
		if !ok[i] {
			continue
		}
		if _, dup := seen[e.Exec]; dup {
			continue
		}
		seen[e.Exec] = struct{}{}
		out = append(out, e)
	}
	return out
}

// ParseDesktopFile parses one XDG .desktop file.
func ParseDesktopFile(path string) (Entry, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Entry{}, false
	}
	defer f.Close()

	var entry Entry
	entry.Path = path
	entry.Kind = KindApp
	inSection := false
	noDisplay, hidden := false, false

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inSection = line == "[Desktop Entry]"
			continue
		}
		if !inSection {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, val := parts[0], parts[1]
		switch key {
		case "Name":
			if entry.Name == "" {
				entry.Name = val
			}
		case "Exec":
			if entry.Exec == "" {
				entry.Exec = strings.TrimSpace(val)
			}
		case "Icon":
			entry.Icon = strings.TrimSpace(val)
		case "NoDisplay":
			noDisplay = val == "true"
		case "Hidden":
			hidden = val == "true"
		}
	}

	if entry.Name == "" || entry.Exec == "" || noDisplay || hidden {
		return Entry{}, false
	}
	if _, isAppImg := AppImagePathFromExec(entry.Exec); isAppImg {
		entry.Kind = KindAppImage
	}
	entry.Prepare()
	return entry, true
}

// PathBinDirs returns the $PATH directories in search order plus standard and extra dirs.
func PathBinDirs(extra []string) []string {
	var dirs []string
	seen := make(map[string]struct{}, 16)
	add := func(dir string) {
		if dir == "" || !filepath.IsAbs(dir) {
			return
		}
		dir = filepath.Clean(dir)
		if _, ok := seen[dir]; ok {
			return
		}
		seen[dir] = struct{}{}
		dirs = append(dirs, dir)
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		add(dir)
	}
	for _, dir := range extra {
		add(ExpandHome(strings.TrimSpace(dir)))
	}
	add("/usr/local/bin")
	add("/usr/bin")
	return dirs
}

// ScanPathBinaries collects executable names from $PATH and extra directories.
func ScanPathBinaries(extra []string) []string {
	dirs := PathBinDirs(extra)
	out := make([]string, 0, 4096)
	for _, dir := range dirs {
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		des, _ := f.ReadDir(-1)
		f.Close()
		for _, de := range des {
			name := de.Name()
			if name == "" || name[0] == '.' || de.IsDir() {
				continue
			}
			out = append(out, name)
		}
	}
	sort.Strings(out)
	uniq := out[:0]
	for i, name := range out {
		if i > 0 && name == out[i-1] {
			continue
		}
		uniq = append(uniq, name)
	}
	return uniq
}

var flagTokenRe = regexp.MustCompile(`^--?[A-Za-z0-9][A-Za-z0-9_-]*`)

var (
	manOnce sync.Once
	manPath string
)

// ManAvailable reports whether man (and therefore the mandb index) is available.
func ManAvailable() bool {
	manOnce.Do(func() { manPath, _ = exec.LookPath("man") })
	return manPath != ""
}

// FlagsFromMan runs `man <cmd>` and extracts flag tokens from lines starting with "-".
func FlagsFromMan(cmd string) ([]string, bool) {
	if !ManAvailable() {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	c := exec.CommandContext(ctx, manPath, "--", cmd)
	c.Env = append(os.Environ(), "MANWIDTH=120", "MANPAGER=cat", "PAGER=cat")
	data, err := c.Output()
	if err != nil && len(data) == 0 {
		return nil, false
	}
	seen := map[string]bool{}
	var out []string
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "-") {
			continue
		}
		tok := flagTokenRe.FindString(line)
		if tok == "" {
			continue
		}
		if seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	if len(out) == 0 {
		return nil, false
	}
	sort.Strings(out)
	return out, true
}
