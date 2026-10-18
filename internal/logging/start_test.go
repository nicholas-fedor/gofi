// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStart covers the log of a run: what gofi and the standard logger write lands in the file,
// stop puts the standard logger back, and a level that does not parse opens nothing. It changes
// the standard logger, which is global, so it does not run in parallel.
func TestStart(t *testing.T) {
	out, flags := log.Writer(), log.Flags()
	path := filepath.Join(t.TempDir(), "gofi.log")

	logger, stop, err := Start(t.Context(), path, "info")
	require.NoError(t, err)

	logger.Info().Msg("starting")
	log.Print("a library line")
	require.Eventually(t, func() bool {
		data, readErr := os.ReadFile(path)

		return readErr == nil && strings.Contains(string(data), "a library line")
	}, time.Second, time.Millisecond)

	require.NoError(t, stop())
	assert.Equal(t, out, log.Writer())
	assert.Equal(t, flags, log.Flags())

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "starting")

	_, none, err := Start(t.Context(), path, "loud")
	require.Error(t, err)
	assert.Nil(t, none)
}
