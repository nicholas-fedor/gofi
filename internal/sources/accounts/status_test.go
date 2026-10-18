// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestStatusOf covers which errors ask the user to sign in again, and every other error
// counting as offline, whether or not it is wrapped.
func TestStatusOf(t *testing.T) {
	t.Parallel()

	// tests lists each call outcome and the status it gives a source.
	tests := []struct {
		// err is the call's error.
		err error
		// name names the case.
		name string
		// want is the status.
		want Status
	}{
		{name: "success", err: nil, want: StatusConnected},
		{name: "sign in again", err: fmt.Errorf("albums: %w", sources.ErrSignIn), want: StatusSignIn},
		{name: "keyring out of reach", err: fmt.Errorf("open secrets: %w", secrets.ErrUnavailable), want: StatusSignIn},
		{name: "no track listing", err: fmt.Errorf("tracks: %w", sources.ErrNoTrackListing), want: StatusConnected},
		{name: "timed out", err: fmt.Errorf("albums: %w", context.DeadlineExceeded), want: StatusOffline},
		{name: "unreachable", err: errors.New("dial tcp: connection refused"), want: StatusOffline},
		{name: "unknown kind", err: ErrUnknownKind, want: StatusOffline},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, StatusOf(tt.err))
		})
	}
}
