// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSandboxEnvIsExplicit covers that a sandbox builds gofi's environment from its own list.
// A variable of the caller's, such as GOFI_E2E_BINARY, reaches gofi only when the caller passes
// it in. The test sets a variable of the process, so it runs alone.
func TestSandboxEnvIsExplicit(t *testing.T) {
	t.Setenv("GOFI_E2E_BINARY", "/tmp/gofi-under-test")
	t.Setenv("GOFI_E2E_SANDBOX_PROBE", "caller")

	sb, err := NewSandbox("gofi", []string{"GOFI_LOG_LEVEL=info"})
	require.NoError(t, err)

	t.Cleanup(func() { _ = sb.Remove() })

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
