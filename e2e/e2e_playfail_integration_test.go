// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/stationtest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestFailedPlay covers playing what does not open while something plays:
//   - the track or station playing stops at once rather than playing on out of sight.
//   - the toast names what failed.
//   - gofi status agrees with the screen.
func TestFailedPlay(t *testing.T) {
	t.Parallel()

	t.Run("a dead station after a live one", func(t *testing.T) {
		t.Parallel()

		station := stationtest.New()
		t.Cleanup(station.Close)

		dead := deadURL(t)
		tui := startFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
			_, err := sb.Run(ctx, "", "radio", "add", "Dead Air", dead)
			if err != nil {
				return err
			}

			return setup.AddStation(ctx, sb, "Groove Salad", station)
		})

		tui.Press(terminal.ViewRadio)
		tui.WaitForFunc(t, "the stations", containsAll("Radio 2 stations", "Dead Air", "Groove Salad"), screenTimeout)

		tui.Press("end", "enter")
		tui.WaitForFunc(t, "the live station", containsAll("Bonobo - Kerala", liveBadge), screenTimeout)

		tui.Press("home", "enter")
		tui.WaitForFunc(t, "the failure", func(screen []string) bool {
			return terminal.Contains(screen, "Could not play Dead Air") && !terminal.Contains(screen, "Bonobo - Kerala")
		}, screenTimeout)

		status := statusOf(t, tui)
		assert.True(t, strings.HasPrefix(status, "stopped  Dead Air\n"), "the old station stopped: %s", status)
		assert.Contains(t, status, `error  open "Dead Air"`)
		assert.Contains(t, status, "HTTP 503")

		tui.Press(terminal.ViewQueue)
		tui.WaitForFunc(t, "the queue", containsAll("Queue 1 station", "played 0 · up next 0", "live"),
			screenTimeout)
	})

	t.Run("an unreadable track after another album's", func(t *testing.T) {
		t.Parallel()

		if os.Geteuid() == 0 {
			t.Skip("root reads a file whatever its mode")
		}

		tui := startFull(t, "", nil)
		playMezzanine(t, tui)

		locked := filepath.Join(tui.Sandbox().Music, "Massive Attack", "Blue Lines", "01 Safe from Harm.wav")
		require.NoError(t, os.Chmod(locked, 0))
		// The mode comes back before the sandbox is checked for leaks, which reads every file.
		t.Cleanup(func() { _ = os.Chmod(locked, 0o600) })

		tui.Press("esc", "down", "enter")
		tui.WaitForFunc(t, "Blue Lines", containsAll("gofi › Albums › Blue Lines", "Safe from Harm"), screenTimeout)

		tui.Press("enter")
		// The next track shows while it opens, so the wait lasts until it has opened.
		tui.WaitForFunc(t, "the next track", func(screen []string) bool {
			return containsAll("Could not play Safe from Harm", "Unfinished Sympathy")(screen) &&
				!terminal.Contains(screen, "Angel") && !terminal.Contains(screen, "◐ loading")
		}, screenTimeout)

		status := statusOf(t, tui)
		assert.True(t, strings.HasPrefix(status, "playing  Unfinished Sympathy · Massive Attack · Blue Lines\n"),
			"the readable track plays and the old one stopped: %s", status)
		assert.Contains(t, status, `error  open "Safe from Harm"`)
		assert.Contains(t, status, "permission denied")
	})
}

// statusOf returns what gofi status prints for the running gofi.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi.
//
// Returns:
//   - string: the status.
func statusOf(t *testing.T, tui *harness.TUI) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), screenTimeout)
	defer cancel()

	out, err := tui.Sandbox().Run(ctx, "", "status")
	require.NoError(t, err)

	return out
}

// deadURL returns the address of a station that answers every request with 503 Service
// Unavailable, as a station that is down does. The server stays up until the test ends, so no
// other server can take its address meanwhile.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the address.
func deadURL(t *testing.T) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, _ *http.Request) {
		resp.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	return server.URL + "/stream"
}
