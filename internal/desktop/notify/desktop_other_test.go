// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package notify

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDesktopOther covers the systems without the notification service, where the desktop shows
// nothing and Probe says so.
func TestDesktopOther(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, newDesktop(nil).send(t.Context(), "Track 1", ""), ErrNoService)

	_, err := Probe(t.Context())
	require.ErrorIs(t, err, ErrUnsupported)
}
