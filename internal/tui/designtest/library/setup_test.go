// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestMusicSetup covers the library counting what it finds and recording each count.
//
// It also covers the library keeping the folders that its Folders method then returns, counting the
// scans, and failing a count whose context ended.
func TestMusicSetup(t *testing.T) {
	t.Parallel()

	setup := &MusicSetup{Found: source.FileCount{Missing: nil, Files: 12}}

	found, err := setup.CountFiles(t.Context(), []string{"/music"})
	require.NoError(t, err)
	assert.Equal(t, 12, found.Files)

	ended, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = setup.CountFiles(ended, []string{"/other"})
	require.ErrorIs(t, err, context.Canceled)

	require.NoError(t, setup.KeepFolders(t.Context(), []string{"/music"}))

	folders, err := setup.Folders(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"/music"}, folders)

	_, err = setup.Scan(t.Context())
	require.NoError(t, err)

	counted, scans := setup.Counted()
	assert.Equal(t, [][]string{{"/music"}, {"/other"}}, counted)
	assert.Equal(t, 1, scans)
}
