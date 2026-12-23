// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package suite

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
)

// Settings fixtures.
const (
	// SecretsPrompt is what gofi asks before it unlocks the secrets file.
	SecretsPrompt = "Secrets passphrase:"
)

// Sizes of the full layout the view tests run at.
const (
	// FullWidth is the width of the 120x36 boards.
	FullWidth = 120
	// FullHeight is the height of the 120x36 boards.
	FullHeight = 36
)

// NewSandbox returns a sandbox for a test that starts gofi itself, removed when the test ends.
//
// Parameters:
//   - t: the test.
//   - env: the environment variables to add, each as NAME=value.
//
// Returns:
//   - *harness.Sandbox: the sandbox.
func NewSandbox(t *testing.T, env ...string) *harness.Sandbox {
	t.Helper()

	sb, err := harness.NewSandbox(Binary, env)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sb.Remove()) })

	return sb
}

// StartLibrary starts gofi at a size with the default library and waits for its albums.
//
// Parameters:
//   - t: the test.
//   - width: the screen's width in cells.
//   - height: the screen's height in cells.
//
// Returns:
//   - *harness.TUI: the running gofi.
func StartLibrary(t *testing.T, width, height int) *harness.TUI {
	t.Helper()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil {
				return fmt.Errorf("seed the library: %w", err)
			}

			return nil
		},
		Binary: Binary, Passphrase: "", Args: nil, Env: nil, Width: width, Height: height, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", StartTimeout)

	return tui
}

// StartSecrets starts gofi with the default library and an encrypted secrets file.
//
// gofi reaches the fakes the environment names, and starts without unlocking the file, since
// nothing is linked yet. The sandbox is kept after gofi quits so its files can be read, and is
// removed when the test ends.
//
// Parameters:
//   - t: the test.
//   - env: the environment variables to add, each as NAME=value.
//
// Returns:
//   - *harness.TUI: the running gofi.
func StartSecrets(t *testing.T, env ...string) *harness.TUI {
	t.Helper()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil {
				return fmt.Errorf("seed the library: %w", err)
			}

			return sb.InitSecrets(ctx, Passphrase)
		},
		Binary: Binary, Passphrase: "", Args: nil, Env: env, Width: FullWidth, Height: FullHeight, Keep: true,
	})
	tui.WaitFor(t, "Mezzanine", StartTimeout)

	return tui
}

// StartFull starts gofi at the 120x36 board's size with the default library, after setup, and waits
// for its albums.
//
// Parameters:
//   - t: the test.
//   - passphrase: unlocks the secrets file, or is empty for none.
//   - seed: prepares the sandbox further, or is nil.
//
// Returns:
//   - *harness.TUI: the running gofi.
func StartFull(
	t *testing.T, passphrase string, seed func(ctx context.Context, sb *harness.Sandbox) error,
) *harness.TUI {
	t.Helper()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil {
				return fmt.Errorf("seed the library: %w", err)
			}

			if seed == nil {
				return nil
			}

			return seed(ctx, sb)
		},
		Binary: Binary, Passphrase: passphrase, Args: nil, Env: nil, Width: FullWidth, Height: FullHeight,
		Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", StartTimeout)

	return tui
}

// PlayMezzanine opens Mezzanine, the newest album, and plays it from its first track.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi, on its albums.
func PlayMezzanine(t *testing.T, tui *harness.TUI) {
	t.Helper()

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Angel playing", ContainsAll("Now playing", "Angel", "0:01"), ScreenTimeout)
}
