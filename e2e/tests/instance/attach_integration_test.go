// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package instance_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestAttach covers gofi opening the TUI of gofi serve:
//   - q closes the TUI, and gofi serve plays on.
//   - gofi opens the TUI again as it was left, in a terminal of another size.
//   - a third terminal takes the TUI over from the second, which says so as it exits.
//   - the third terminal opens the TUI afresh, since ui.resume is off.
//   - Q quits gofi serve.
func TestAttach(t *testing.T) {
	t.Parallel()

	sb, err := harness.NewSandbox(suite.Binary, nil)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sb.Remove()) })

	require.NoError(t, setup.SeedLibrary(t.Context(), sb, fixture.DefaultLibrary()))

	svc, err := sb.Serve(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, svc.Stop()) })

	first := harness.StartIn(t, sb, harness.Options{Binary: suite.Binary, Width: 120, Height: 36})
	first.WaitFor(t, "Mezzanine", suite.StartTimeout)
	first.Press(terminal.ViewTracks)
	first.WaitFor(t, "gofi › Tracks", suite.ScreenTimeout)
	first.Press("q")
	first.WaitExit(t, suite.StartTimeout)

	_, err = sb.Run(t.Context(), "", "status")
	require.NoError(t, err, "gofi serve plays on after q")

	second, err := harness.LaunchIn(t.Context(), sb, &harness.Options{Width: 100, Height: 30})
	require.NoError(t, err)
	require.NoError(t, second.Wait(t.Context(), func(screen []string) bool {
		return terminal.Contains(screen, "gofi › Tracks")
	}), "the TUI opens as it was left")

	_, err = sb.Run(t.Context(), "", "config", "set", "ui.resume", "false")
	require.NoError(t, err)

	third := harness.StartIn(t, sb, harness.Options{Binary: suite.Binary, Width: 80, Height: 24})
	third.WaitFor(t, "Mezzanine", suite.StartTimeout)
	assert.False(t, terminal.Contains(third.Term().Screen(), "gofi › Tracks"), "the TUI opens afresh with ui.resume off")

	ctx, cancel := context.WithTimeout(t.Context(), suite.StartTimeout)
	defer cancel()

	require.Error(t, second.WaitExit(ctx), "the replaced gofi exits with the reason")
	assert.Contains(t, second.Text(), "gofi opened in another terminal")
	_ = second.Close()

	third.Press("Q")
	third.WaitExit(t, suite.StartTimeout)

	_, err = sb.Run(t.Context(), "", "status")
	require.Error(t, err, "Q quits gofi serve")
}
