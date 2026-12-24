// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package library_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/suite"
)

// TestHistoryRecordsPlays covers the running gofi recording a play once a track has been heard for
// 30 seconds, which gofi history then lists, and gofi favorite add --current marking the track.
func TestHistoryRecordsPlays(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	suite.PlayAlbum(t, tui, "Mezzanine", "Angel")
	tui.WaitForFunc(t, "Angel heard for 30 seconds", suite.ElapsedAtLeast(31*time.Second, time.Minute), 45*time.Second)

	ctx, cancel := context.WithTimeout(t.Context(), suite.ScreenTimeout)
	defer cancel()

	sb := tui.Term().Sandbox()

	require.Eventually(t, func() bool {
		out, err := sb.Run(ctx, "", "history")

		return err == nil && strings.Contains(out, "Angel")
	}, suite.ScreenTimeout, 200*time.Millisecond, "gofi history lists the play")

	_, err := sb.Run(ctx, "", "favorite", "add", "--current")
	require.NoError(t, err)

	out, err := sb.Run(ctx, "", "favorite", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "Angel")
}
