// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
)

// TestCheckDesktop covers the desktop check for each probe result. Only a working bus and
// service pass with a detail, and the rest warn without failing the report, because gofi plays
// without them.
func TestCheckDesktop(t *testing.T) {
	t.Parallel()

	// tests lists each probe result with the detail or warning it gives.
	tests := []struct {
		err        error
		name       string
		server     string
		wantDetail string
		wantWarn   string
	}{
		{name: "both", server: "dunst 1.11.0", wantDetail: "session bus, notifications by dunst 1.11.0"},
		{
			name: "no service", err: fmt.Errorf("probe: %w", notify.ErrNoService),
			wantWarn: "session bus, but no notification service",
		},
		{
			name: "no bus", err: fmt.Errorf("probe: %w", sessionbus.ErrUnreachable),
			wantWarn: "no session bus, so no media controls or notifications",
		},
		{name: "other system", err: notify.ErrUnsupported, wantDetail: "not used on this system"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			check := CheckDesktop(t.Context(), func(ctx context.Context) (string, error) {
				_, ok := ctx.Deadline()
				assert.True(t, ok, "the check is bounded")

				return tt.server, tt.err
			})

			require.NoError(t, check.Err)
			assert.Equal(t, "desktop", check.Name)
			assert.Equal(t, tt.wantDetail, check.Detail)
			assert.Equal(t, tt.wantWarn, check.Warn)
		})
	}
}
