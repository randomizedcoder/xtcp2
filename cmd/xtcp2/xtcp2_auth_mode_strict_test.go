package main

// ───────────────────────────────────────────────────────────────────────
// checkAuthModeStrings — #343: an unknown -listenerAuthMode,
// -listenerAdminAuthMode, LISTENER_AUTH_MODE or LISTENER_ADMIN_AUTH_MODE
// value is refused at startup (exit 64, errUsage) instead of silently
// leaving the mode unset for the credential to infer.
// ───────────────────────────────────────────────────────────────────────

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckAuthModeStrings(t *testing.T) {
	envHelperReset(t)
	f := populatedMainFlags()
	// populatedMainFlags fills every field with a completeness sentinel
	// ("listenerAuthMode-v"), not valid values — blank the two modes the
	// way the daemon's defaults leave them.
	*f.listenerAuthMode = ""
	*f.listenerAdminMode = ""
	if err := checkAuthModeStrings(f); err != nil {
		t.Fatalf("defaults: checkAuthModeStrings = %v, want nil", err)
	}

	// Every spelling ParseMode accepts stays accepted, for all four knobs.
	for _, mode := range []string{"disabled", "disable", "off", "none",
		"raw", "bearer", "hmac-utc-minute", "hmac_utc_minute", "hmac",
		" RAW ", "Hmac-Utc-Minute"} {
		f := populatedMainFlags()
		*f.listenerAuthMode = mode
		*f.listenerAdminMode = mode
		t.Setenv("LISTENER_AUTH_MODE", mode)
		t.Setenv("LISTENER_ADMIN_AUTH_MODE", mode)
		if err := checkAuthModeStrings(f); err != nil {
			t.Errorf("mode %q: checkAuthModeStrings = %v, want nil", mode, err)
		}
	}

	// A typo names the knob, flags and env alike — the operator learns
	// WHICH value, not just that one of four is wrong.
	tests := []struct {
		name  string
		flag  string
		env   string
		knob  string
		value string
	}{
		{"read flag typo", "flag", "", "-listenerAuthMode", "rawy"},
		{"admin flag typo", "admin", "", "-listenerAdminAuthMode", "RAWY"},
		{"read env typo", "", "env", "LISTENER_AUTH_MODE", "unsupported"},
		{"admin env typo", "", "admin", "LISTENER_ADMIN_AUTH_MODE", "hmac-utc-minuet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := populatedMainFlags()
			// Blank both mode flags: populatedMainFlags' sentinels are
			// themselves unknown modes, and each case sets exactly one
			// knob so the refusal is attributable to it.
			*f.listenerAuthMode = ""
			*f.listenerAdminMode = ""
			switch tt.flag {
			case "flag":
				*f.listenerAuthMode = tt.value
			case "admin":
				*f.listenerAdminMode = tt.value
			}
			switch tt.env {
			case "env":
				t.Setenv("LISTENER_AUTH_MODE", tt.value)
			case "admin":
				t.Setenv("LISTENER_ADMIN_AUTH_MODE", tt.value)
			}
			err := checkAuthModeStrings(f)
			if err == nil {
				t.Fatalf("typo %q: checkAuthModeStrings = nil, want the refusal", tt.value)
			}
			if !errors.Is(err, errUsage) {
				t.Errorf("typo %q: err %v is not errUsage (exit 64)", tt.value, err)
			}
			if !strings.Contains(err.Error(), tt.knob) {
				t.Errorf("typo %q: err %v does not name the knob %s", tt.value, err, tt.knob)
			}
			if !strings.Contains(err.Error(), tt.value) {
				t.Errorf("typo %q: err %v does not carry the value", tt.value, err)
			}
		})
	}

	// Blank is unset, not a typo — whitespace-only too, matching the
	// builders' TrimSpace gate.
	t.Run("blank values are unset", func(t *testing.T) {
		f := populatedMainFlags()
		*f.listenerAuthMode = "   "
		*f.listenerAdminMode = "\t"
		t.Setenv("LISTENER_AUTH_MODE", " ")
		t.Setenv("LISTENER_ADMIN_AUTH_MODE", "")
		if err := checkAuthModeStrings(f); err != nil {
			t.Errorf("blank knobs: checkAuthModeStrings = %v, want nil (unset, not a typo)", err)
		}
	})
}

// TestStartupConfigAuthModeTypo runs the real startup path with a typo'd
// mode: startupConfig refuses (nil config, exit 64) BEFORE applySecretFiles
// could read a _FILE, so the operator sees the typo at the flag, not in the
// startup print of a running daemon. The clean control runs first —
// t.Setenv holds for the whole test, so the env-typo block runs last.
func TestStartupConfigAuthModeTypo(t *testing.T) {
	envHelperReset(t)

	// The clean control still builds. defineFlags' defaults are the
	// daemon's own path (prepareConfig is tested on them); only the
	// auth-mode fields are set — populatedMainFlags' sentinels are
	// themselves unknown modes and invalid listener networks. envHelperReset
	// before EACH defineFlags: it swaps in a fresh flag.CommandLine, and
	// defineFlags registers on it — a second call on one set panics.
	envHelperReset(t)
	f := defineFlags()
	*f.listenerAuthMode = "raw"
	*f.listenerAdminMode = "hmac-utc-minute"
	c, code := startupConfig(f)
	if c == nil || code != 0 {
		t.Errorf("clean modes: startupConfig = (%v, %d), want a built config, 0", c, code)
	}

	// The flag knob refuses.
	envHelperReset(t)
	f = defineFlags()
	*f.listenerAuthMode = "rawy"
	c, code = startupConfig(f)
	if c != nil {
		t.Errorf("typo'd mode: startupConfig built a config (want nil)")
	}
	if code != 64 {
		t.Errorf("typo'd mode: startupConfig exit = %d, want 64 (errUsage)", code)
	}

	// The env knob refuses identically.
	envHelperReset(t)
	f = defineFlags()
	t.Setenv("LISTENER_ADMIN_AUTH_MODE", "unsupported")
	c, code = startupConfig(f)
	if c != nil || code != 64 {
		t.Errorf("typo'd env mode: startupConfig = (%v, %d), want (nil, 64)", c, code)
	}
}
