package core

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

var fieldCodeRe = regexp.MustCompile(`%[fFuUdDnNickvm]`)

// CleanExec removes XDG desktop field codes and Flatpak file-forwarding markers.
func CleanExec(raw string) string {
	return SanitizeExec(strings.TrimSpace(fieldCodeRe.ReplaceAllString(raw, "")))
}

// SanitizeExec removes Flatpak file-forwarding markers from the command.
func SanitizeExec(cmd string) string {
	if !strings.Contains(cmd, "@@") && !strings.Contains(cmd, "--file-forwarding") {
		return cmd
	}
	fields := strings.Fields(cmd)
	if len(fields) == 0 || filepath.Base(fields[0]) != "flatpak" {
		return cmd
	}
	out := fields[:0]
	for _, f := range fields {
		if f == "--file-forwarding" || strings.HasPrefix(f, "@@") {
			continue
		}
		out = append(out, f)
	}
	return strings.Join(out, " ")
}

// IsNotFound reports that a launch error means "command not found in $PATH".
func IsNotFound(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, exec.ErrNotFound) {
		return true
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "executable file not found") ||
		strings.Contains(s, "not found in $path") ||
		strings.Contains(s, "no such file or directory")
}

// NeedsShell reports whether the line has to be passed to a shell.
func NeedsShell(line string) bool {
	return strings.ContainsAny(line, " \t|&;<>()$`\"'")
}

// IsExecutableFile reports whether path points to an existing executable file.
func IsExecutableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode().Perm()&0o111 != 0
}

// Launch starts a command line detached in its own session without waiting.
func Launch(line string) error {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}

	var cmd *exec.Cmd
	if !NeedsShell(line) || IsExecutableFile(line) {
		cmd = exec.Command(line)
	} else {
		cmd = exec.Command("sh", "-c", line)
	}

	if devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0); err == nil {
		defer devNull.Close()
		cmd.Stdin = devNull
		cmd.Stdout = devNull
		cmd.Stderr = devNull
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// defaultTerminals lists common Linux terminal emulators in preference order.
var defaultTerminals = []string{
	"x-terminal-emulator",
	"kitty",
	"alacritty",
	"wezterm",
	"foot",
	"konsole",
	"gnome-terminal",
	"xfce4-terminal",
	"xterm",
}

// DetectTerminal returns the configured terminal, $TERMINAL, or the first
// available terminal emulator found in $PATH.
func DetectTerminal(configured string) string {
	if t := strings.TrimSpace(configured); t != "" {
		return t
	}
	if t := strings.TrimSpace(os.Getenv("TERMINAL")); t != "" {
		return t
	}
	for _, cand := range defaultTerminals {
		if path, err := exec.LookPath(cand); err == nil && path != "" {
			return cand
		}
	}
	return "xterm"
}

// BuildTerminalCommand builds the argv slice to execute a shell command inside
// the given terminal emulator.
func BuildTerminalCommand(terminal, command string) (string, []string) {
	term := DetectTerminal(terminal)
	base := filepath.Base(term)
	shellCmd := strings.TrimSpace(command)
	switch base {
	case "gnome-terminal":
		return term, []string{"--", "sh", "-c", shellCmd}
	case "wezterm":
		return term, []string{"start", "--", "sh", "-c", shellCmd}
	case "kitty", "foot":
		return term, []string{"sh", "-c", shellCmd}
	default:
		return term, []string{"-e", "sh", "-c", shellCmd}
	}
}

// LaunchInTerminal executes command inside the user's preferred terminal emulator.
func LaunchInTerminal(command, configuredTerminal string) error {
	command = strings.TrimSpace(command)
	if command == "" {
		return nil
	}
	term, args := BuildTerminalCommand(configuredTerminal, command)
	cmd := exec.Command(term, args...)
	if devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0); err == nil {
		defer devNull.Close()
		cmd.Stdin = devNull
		cmd.Stdout = devNull
		cmd.Stderr = devNull
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
