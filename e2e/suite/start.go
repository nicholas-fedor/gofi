// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package suite

import (
	"context"
	"fmt"
	"testing"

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

	return startSeeded(t, harness.Options{
		Setup: nil, Binary: Binary, Passphrase: "", Args: nil, Env: nil, Width: width, Height: height,
	})
}

// StartSecrets starts gofi with the default library and an encrypted secrets file, and waits for its
// albums.
//
// gofi reaches the fakes the environment names. It starts without unlocking the file, since nothing is
// linked yet.
//
// Parameters:
//   - t: the test.
//   - env: the environment variables to add, each as NAME=value.
//
// Returns:
//   - *harness.TUI: the running gofi.
func StartSecrets(t *testing.T, env ...string) *harness.TUI {
	t.Helper()

	return startSeeded(t, harness.Options{
		Setup:  func(ctx context.Context, sb *harness.Sandbox) error { return sb.InitSecrets(ctx, Passphrase) },
		Binary: Binary, Passphrase: "", Args: nil, Env: env, Width: FullWidth, Height: FullHeight,
	})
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

	return startSeeded(t, harness.Options{
		Setup: seed, Binary: Binary, Passphrase: passphrase, Args: nil, Env: nil, Width: FullWidth, Height: FullHeight,
	})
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

// startSeeded starts gofi with the default library and waits for its first screen, from the albums down
// to the player that plays nothing.
//
// The terminal can show a frame that is still being drawn, so the first album alone does not mean that
// the rest is there to read.
//
// Parameters:
//   - t: the test.
//   - opts: the options, whose Setup runs once the library is seeded, or is nil.
//
// Returns:
//   - *harness.TUI: the running gofi.
func startSeeded(t *testing.T, opts harness.Options) *harness.TUI {
	t.Helper()

	further := opts.Setup

	opts.Setup = func(ctx context.Context, sb *harness.Sandbox) error {
		err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
		if err != nil {
			return fmt.Errorf("seed the library: %w", err)
		}

		if further == nil {
			return nil
		}

		return further(ctx, sb)
	}

	tui := harness.Start(t, opts)
	tui.WaitForFunc(t, "the library",
		ContainsAll("Mezzanine", "Blue Lines", "Homogenic", "Nothing playing", "your library"), StartTimeout)

	return tui
}
