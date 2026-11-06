// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// TestToastAsk covers a view's ask for a toast. The TUI shows it, and logs the failure a toast
// tells of with the toast's title. A toast of no failure logs nothing.
func TestToastAsk(t *testing.T) {
	t.Parallel()

	// tests lists each ask and whether it is logged.
	tests := []struct {
		ask    tuiview.ToastMsg
		name   string
		logged bool
	}{
		{
			name: "stopped", logged: false,
			ask: tuiview.ToastMsg{Err: nil, Title: "Stopped adding Air", Body: "1 of 5 albums added", Kind: toast.Info},
		},
		{
			name: "failed", logged: true,
			ask: tuiview.ToastMsg{Err: errEditor, Title: "Could not add Air", Body: toast.LogBody, Kind: toast.Error},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer

			m, _ := newTestModel(t, "dark")
			m.log = zerolog.New(&logs)

			_, took := m.navigate(tt.ask)
			require.True(t, took)

			shown := m.view.toasts.Shown()
			require.Len(t, shown, 1)
			assert.Equal(t, tt.ask.Title, shown[0].Title)
			assert.Equal(t, tt.ask.Body, shown[0].Body)
			assert.Equal(t, tt.ask.Kind, shown[0].Kind)
			assert.Equal(t, tt.logged, bytes.Contains(logs.Bytes(), []byte(`"toast":"Could not add Air"`)))
		})
	}
}
