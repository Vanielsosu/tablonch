package main

import (
	"testing"
)

// TestLayoutCmdEnvPrefersTablonch checks that the TABLONCH_LAYOUT_CMD variable
// wins over the legacy GOLAUNCHER_LAYOUT_CMD name.
func TestLayoutCmdEnvPrefersTablonch(t *testing.T) {
	t.Setenv("TABLONCH_LAYOUT_CMD", "true")
	t.Setenv("GOLAUNCHER_LAYOUT_CMD", "false")

	kl := detectKeyboardLayout()
	if kl == nil {
		t.Fatal("detectKeyboardLayout() = nil, want the env-var backend")
	}
	if kl.name != "TABLONCH_LAYOUT_CMD" {
		t.Errorf("name = %q, want TABLONCH_LAYOUT_CMD", kl.name)
	}
	if err := kl.set(0); err != nil {
		t.Errorf("set(0) = %v, want nil", err)
	}
}

// TestLayoutCmdEnvLegacyFallback checks that the upstream variable name keeps
// working so existing hotkey setups do not break.
func TestLayoutCmdEnvLegacyFallback(t *testing.T) {
	t.Setenv("TABLONCH_LAYOUT_CMD", "")
	t.Setenv("GOLAUNCHER_LAYOUT_CMD", "true")

	kl := detectKeyboardLayout()
	if kl == nil {
		t.Fatal("detectKeyboardLayout() = nil, want the legacy env-var backend")
	}
	if kl.name != "TABLONCH_LAYOUT_CMD" {
		t.Errorf("name = %q", kl.name)
	}
	if err := kl.set(0); err != nil {
		t.Errorf("set(0) = %v, want nil", err)
	}
}

// TestSwitchLayoutNilCurrentDoesNotPanic covers the TABLONCH_LAYOUT_CMD case:
// the previous layout cannot be queried, so the backend has a nil current
// slice. Switching must not crash and the returned restore callback must be
// safe to call.
func TestSwitchLayoutNilCurrentDoesNotPanic(t *testing.T) {
	t.Setenv("TABLONCH_LAYOUT_CMD", "true")
	kl := detectKeyboardLayout()
	if kl == nil {
		t.Fatal("detectKeyboardLayout() = nil, want the env-var backend")
	}
	restore := switchLayout(kl, 0, false)
	if restore != nil {
		t.Error("env-var backend cannot restore a previous layout, want nil restore")
	}

	// A fake layout with a nil current slice exercises the guard directly.
	setCalls := 0
	fake := &keyboardLayout{
		name: "fake",
		set: func(int) error {
			setCalls++
			return nil
		},
	}
	if restore := switchLayout(fake, 0, true); restore != nil {
		t.Error("switchLayout with nil current should not return a restore callback")
	}
	if setCalls != 1 {
		t.Errorf("set called %d times, want 1", setCalls)
	}
	restoreLayout(fake, "English (US)")
}

// TestEnvFirst makes sure precedence and empty handling are predictable.
func TestEnvFirst(t *testing.T) {
	t.Setenv("TEST_ENV_FIRST_A", "")
	t.Setenv("TEST_ENV_FIRST_B", "  fallback  ")
	if got := envFirst("TEST_ENV_FIRST_A", "TEST_ENV_FIRST_B"); got != "fallback" {
		t.Errorf("envFirst = %q, want %q", got, "fallback")
	}
	if got := envFirst("TEST_ENV_FIRST_MISSING"); got != "" {
		t.Errorf("envFirst(missing) = %q, want empty", got)
	}
}
