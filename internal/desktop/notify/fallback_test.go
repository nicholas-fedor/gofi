// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// TestFallback covers where each notification shows as the desktop's answer changes. It shows in
// one place at most. The log says once why the terminal shows the notifications, and again once
// the desktop has shown another.
func TestFallback(t *testing.T) {
	t.Parallel()

	var (
		buf      syncBuffer
		terminal []string
	)

	log := zerolog.New(&buf)
	desktop := &fakeSender{err: nil, list: nil}
	out := &fallback{
		desktop: desktop, terminal: func(summary, _ string) { terminal = append(terminal, summary) }, log: &log,
		logged: false,
	}

	// tests lists what the desktop answers, in order.
	tests := []struct {
		name       string
		desktop    error
		wantErr    error
		inTerminal bool
		logs       int
	}{
		{name: "shown", desktop: nil, wantErr: nil, inTerminal: false, logs: 0},
		{name: "no bus", desktop: fmt.Errorf("connect: %w", followers.ErrUnavailable), inTerminal: true, logs: 1},
		{name: "no service", desktop: fmt.Errorf("ask: %w", ErrNoService), inTerminal: true, logs: 1},
		{name: "shown again", desktop: nil, wantErr: nil, inTerminal: false, logs: 1},
		{name: "refused", desktop: errNoDaemon, wantErr: errNoDaemon, inTerminal: false, logs: 1},
		{name: "service gone", desktop: ErrNoService, wantErr: nil, inTerminal: true, logs: 2},
	}

	for _, tt := range tests {
		terminal, desktop.err = nil, tt.desktop

		err := out.send(t.Context(), tt.name, "")
		if tt.wantErr == nil {
			require.NoError(t, err, tt.name)
		} else {
			require.ErrorIs(t, err, tt.wantErr, tt.name)
		}

		assert.Equal(t, tt.inTerminal, len(terminal) == 1, tt.name)
		assert.Equal(t, tt.logs, strings.Count(buf.String(), "the terminal shows"), tt.name)
	}
}
