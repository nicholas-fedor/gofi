// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCount covers counting the fixture tree as a scan would read it:
//   - every audio file but the hidden one and the notes.
//   - each folder given once.
//   - a missing folder reported and left out.
//   - nothing written to the index.
func TestCount(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	missing := filepath.Join(t.TempDir(), "gone")

	found, err := NewScanner(db).Count(t.Context(), []string{root, missing})
	require.NoError(t, err)
	assert.Equal(t, 5, found.Files)
	assert.Equal(t, []string{missing}, found.Missing)

	assert.Empty(t, indexedTracks(t, db), "counting indexes nothing")
}

// TestCountCanceled covers a count whose context is already canceled, which returns
// [context.Canceled].
func TestCountCanceled(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := NewScanner(db).Count(ctx, []string{root})
	require.ErrorIs(t, err, context.Canceled)
}
