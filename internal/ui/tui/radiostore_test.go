// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/stations"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestRadioStore covers the stored stations becoming rows by name, with only the name and the
// URL filled in, a closed store failing the listing, and no store listing nothing.
func TestRadioStore(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	lister := radioStore{db: db}

	none, err := lister.Stations(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none)

	_, err = stations.Add(t.Context(), db, "KEXP 90.3", "https://kexp.example/stream")
	require.NoError(t, err)

	_, err = stations.Add(t.Context(), db, "FIP", "https://fip.example/stream.mp3")
	require.NoError(t, err)

	rows, err := lister.Stations(t.Context())
	require.NoError(t, err)

	assert.Equal(t, []radioStation{
		{
			name: "FIP", url: "https://fip.example/stream.mp3", genre: "", codec: "", country: "", kbps: 0,
			decoder: radioDecoderUnknown, variable: false,
		},
		{
			name: "KEXP 90.3", url: "https://kexp.example/stream", genre: "", codec: "", country: "", kbps: 0,
			decoder: radioDecoderUnknown, variable: false,
		},
	}, rows)

	require.NoError(t, db.Close())

	_, err = lister.Stations(t.Context())
	require.Error(t, err, "a closed store fails the listing")

	rows, err = radioStore{db: nil}.Stations(t.Context())
	require.NoError(t, err)
	assert.Empty(t, rows, "a model without a store lists no stations")
}
