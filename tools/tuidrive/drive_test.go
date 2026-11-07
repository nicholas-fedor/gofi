// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
)

// TestMain runs the tests through the shared build of gofi.
func TestMain(m *testing.M) {
	os.Exit(suite.Main(m))
}

// TestDrive covers the driver commands as tuidrive runs them, the mouse commands among them:
//   - each prints the screen once it settles.
//   - a bad command prints its error, and the driver carries on.
//   - quit reports a clean exit.
func TestDrive(t *testing.T) {
	t.Parallel()

	snapshot := filepath.Join(t.TempDir(), "mini.txt")
	script := strings.Join([]string{
		"wait Mezzanine 20s", "# a comment", "", "keys /", "type mezz", "wait Local 4 5s", "keys esc esc",
		"resize 37 12", "wait UP NEXT", "cell 2 1", "click 0 0", "wheel down 5 3", "dclick 5 3", "wheel sideways 1 1",
		"wheel", "click 1", "bogus", "resize 37", "sleep 10ms", "screen",
		"snapshot " + snapshot, "log", "quit", "keys q",
	}, "\n")

	term, err := harness.Launch(t.Context(), &harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			return setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: nil, Width: 80, Height: 24, Keep: false,
	})
	require.NoError(t, err)

	var out bytes.Buffer

	require.NoError(t, runCommands(t.Context(), term, strings.NewReader(script), &out))

	text := out.String()

	assert.Contains(t, text, "== start (80x24)")
	assert.Contains(t, text, "== type mezz (80x24)")
	assert.Contains(t, text, "Local 4")
	assert.Contains(t, text, "== resize 37 12 (37x12)")
	assert.Contains(t, text, `cell 2 1: "U" fg=#`)
	assert.Contains(t, text, "== click 0 0 (37x12)")
	assert.Contains(t, text, "== wheel down 5 3 (37x12)")
	assert.Contains(t, text, "== dclick 5 3 (37x12)")
	assert.Contains(t, text, `error: bad arguments: want up or down, got "sideways"`)
	assert.Contains(t, text, "error: bad arguments: want up or down and a cell")
	assert.Contains(t, text, `error: unknown command: "bogus"`)
	assert.Contains(t, text, "error: bad arguments")
	assert.Contains(t, text, `"message":"starting"`)
	assert.True(t, strings.HasSuffix(text, "== quit\nexit: clean\n"), "quit ends the script")
	assert.NotContains(t, text, "== keys q", "nothing runs after quit")

	saved, err := os.ReadFile(snapshot)
	require.NoError(t, err)
	assert.Contains(t, string(saved), "UP NEXT")
}
