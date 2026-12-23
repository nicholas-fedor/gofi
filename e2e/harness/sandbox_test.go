// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSandboxClose covers the end of a sandbox. Close removes it, and reports a credential one of its
// files held.
func TestSandboxClose(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name describes the sandbox.
		name string
		// content is the text of a file in the sandbox.
		content string
		// want is the failure, or nil.
		want error
	}{
		{name: "clean", content: "nothing secret", want: nil},
		{name: "leaked", content: "server-token-1", want: errLeak},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sb, err := NewSandbox("gofi", nil)
			require.NoError(t, err)

			t.Cleanup(func() { _ = sb.remove() })

			require.NoError(t, os.WriteFile(filepath.Join(sb.Home, "notes"), []byte(tt.content), fileMode))

			require.ErrorIs(t, sb.Close(), tt.want)
			assert.NoDirExists(t, sb.Root)
		})
	}
}

// TestSandboxEnvIsExplicit covers a sandbox building gofi's environment from its own list. A
// variable of the caller's, such as GOFI_E2E_BINARY, reaches gofi only when the caller passes it
// in. The test sets a variable of the process, so it runs alone.
func TestSandboxEnvIsExplicit(t *testing.T) {
	t.Setenv("GOFI_E2E_BINARY", "/tmp/gofi-under-test")
	t.Setenv("GOFI_E2E_SANDBOX_PROBE", "caller")

	sb, err := NewSandbox("gofi", []string{"GOFI_LOG_LEVEL=info"})
	require.NoError(t, err)

	t.Cleanup(func() { _ = sb.remove() })

	names := make([]string, 0, len(sb.Env()))

	for _, entry := range sb.Env() {
		name, _, _ := strings.Cut(entry, "=")
		names = append(names, name)
	}

	assert.ElementsMatch(t, []string{
		"PATH", "TERM", "COLORTERM", "LANG", "GOFI_DATA_DIR", "GOFI_LOG_LEVEL", "DBUS_SESSION_BUS_ADDRESS",
		"HOME", "XDG_CACHE_HOME", "XDG_CONFIG_DIRS", "XDG_CONFIG_HOME", "XDG_DATA_DIRS", "XDG_DATA_HOME",
		"XDG_MUSIC_DIR", "XDG_RUNTIME_DIR", "XDG_STATE_HOME", "GOFI_LOG_LEVEL",
	}, names, "the sandbox's own list and the caller's extra variable")
	assert.False(t, slices.Contains(names, "GOFI_E2E_BINARY"), "the binary's variable stays out")
}
