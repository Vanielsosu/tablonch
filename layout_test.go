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
