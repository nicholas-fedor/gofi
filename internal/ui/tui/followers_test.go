// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sessionbus"
)

// TestDesktopStopped covers the log line of a desktop integration that ends: none for a clean
// stop, Info for a session without a bus, and Warn for any other failure.
func TestDesktopStopped(t *testing.T) {
	t.Parallel()

	// tests lists each result with the log level it gives, or "" for no line.
	tests := []struct {
		err   error
		name  string
		level string
	}{
		{name: "clean stop", err: nil, level: ""},
		{name: "no bus", err: fmt.Errorf("media controls: %w", sessionbus.ErrUnreachable), level: "info"},
		{name: "failure", err: errors.New("export failed"), level: "warn"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			log := zerolog.New(&buf)
			desktopStopped(&log, "media controls", tt.err)

			if tt.level == "" {
				assert.Empty(t, buf.String())

				return
			}

			assert.Contains(t, buf.String(), `"level":"`+tt.level+`"`)
			assert.Contains(t, buf.String(), `"integration":"media controls"`)
		})
	}
}
