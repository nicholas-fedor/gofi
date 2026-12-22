// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestSearch covers printing matches, a search without matches, and a failed search or write.
func TestSearch(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	setPaths(t, sess, copyFixture(t))
	require.NoError(t, scanSession(t, &bytes.Buffer{}, sess))

	t.Run("matches", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer
		require.NoError(t, searchLibrary(t.Context(), &out, sess, "angel"))
		assert.Equal(t, "Massive Attack - Angel (Mezzanine)  0:00\n", out.String())
	})

	t.Run("no matches", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer
		require.NoError(t, searchLibrary(t.Context(), &out, sess, "nothing like this"))
		assert.Empty(t, out.String())
	})

	t.Run("write fails", func(t *testing.T) {
		t.Parallel()

		require.ErrorIs(t, searchLibrary(t.Context(), failWriter{}, sess, "massive"), errWrite)
	})
}

// TestSearchClosedStore covers a search that the database rejects.
func TestSearchClosedStore(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), storetest.DataDir(t))
	require.NoError(t, err)
	require.NoError(t, sess.Store.Close())

	err = searchLibrary(t.Context(), &bytes.Buffer{}, sess, "angel")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "search the local files")

	_ = sess.Close()
}

// TestDescribe covers the optional artist and album parts and the duration format.
func TestDescribe(t *testing.T) {
	t.Parallel()

	// tests lists tracks and the line describe renders for each.
	tests := []struct {
		name  string
		track local.Track
		want  string
	}{
		{
			name:  "title only",
			track: local.Track{Title: "demo", Duration: 5 * time.Second},
			want:  "demo  0:05",
		},
		{
			name: "full",
			track: local.Track{
				Title: "Teardrop", Artist: "Massive Attack", Album: "Mezzanine",
				Duration: 5*time.Minute + 31*time.Second,
			},
			want: "Massive Attack - Teardrop (Mezzanine)  5:31",
		},
		{
			name:  "an hour or longer",
			track: local.Track{Title: "Mix", Duration: time.Hour + time.Minute + 5*time.Second},
			want:  "Mix  1:01:05",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, describe(&tt.track))
		})
	}
}
