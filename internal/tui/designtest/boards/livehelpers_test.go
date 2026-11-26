// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// liveRows returns the plain rows of the TUI over the design sources at a size, showing st in the
// Albums view.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//   - st: the playback state.
//
// Returns:
//   - []string: the rows.
func liveRows(t *testing.T, width, height int, st *playback.State) []string {
	t.Helper()

	return strings.Split(drawn(t, shownBoard, "radio-120x36", width, height, st).Plain(), "\n")
}

// withNext returns st with Man Next Door queued after the station.
//
// Parameters:
//   - st: the state.
//
// Returns:
//   - playback.State: the state with one more entry.
func withNext(st playback.State) playback.State {
	st.Queue = append(st.Queue, designtest.State().Queue[1])

	return st
}
