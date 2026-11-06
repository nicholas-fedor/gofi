// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/oauth"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google/googletest"
)

// TestItems covers a playlist's videos, 50 to a page, with the private video the API lists. It
// also covers the lengths of videos and a playlist the API does not have.
func TestItems(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1, Items: 60})
	session := newTestClient(fake).Session(&oauth.MemoryKeeper{}, refreshOnly())
	ctx := t.Context()

	first, err := session.Items(ctx, googletest.PlaylistID(0), "")
	require.NoError(t, err)
	require.Len(t, first.Items, 50)
	assert.NotEmpty(t, first.Next)
	assert.Equal(t, googletest.PrivateTitle, first.Items[0].Title)
	assert.Equal(t, googletest.VideoID(0, 1), first.Items[1].Video)
	assert.Equal(t, "Artist 0 - Topic", first.Items[1].Channel)

	second, err := session.Items(ctx, googletest.PlaylistID(0), first.Next)
	require.NoError(t, err)
	assert.Len(t, second.Items, 10)
	assert.Empty(t, second.Next)

	lengths, err := session.Durations(ctx, []string{googletest.VideoID(0, 1), googletest.VideoID(0, 2)})
	require.NoError(t, err)
	assert.Equal(t, map[string]time.Duration{
		googletest.VideoID(0, 1): 3*time.Minute + 5*time.Second, googletest.VideoID(0, 2): 3*time.Minute + 5*time.Second,
	}, lengths)

	missing := googletest.New(t, &googletest.Options{Channel: "nick", Items: 5, Gone: []string{googletest.VideoID(0, 2)}})

	gone, err := newTestClient(missing).Session(&oauth.MemoryKeeper{}, refreshOnly()).
		Durations(ctx, []string{googletest.VideoID(0, 1), googletest.VideoID(0, 2)})
	require.NoError(t, err)
	assert.Equal(t, []string{googletest.VideoID(0, 1)}, slices.Collect(maps.Keys(gone)), "a video the API leaves out is absent")

	empty, err := session.Durations(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, empty)

	_, err = session.Items(ctx, "PLmissing", "")
	require.ErrorIs(t, err, ErrNotFound)
}

// TestParseDuration covers the lengths ISO 8601 writes, and text that is none. A length past
// the longest Duration, about 292 years, is none on every platform, rather than a wrapped or
// saturated number.
func TestParseDuration(t *testing.T) {
	t.Parallel()

	// cases lists each text with its length, or false for one that is none.
	cases := []struct {
		text string
		want time.Duration
		ok   bool
	}{
		{text: "PT4M13S", want: 4*time.Minute + 13*time.Second, ok: true},
		{text: "PT1H2M3S", want: time.Hour + 2*time.Minute + 3*time.Second, ok: true},
		{text: "P1DT2H", want: 26 * time.Hour, ok: true},
		{text: "PT0.5S", want: 500 * time.Millisecond, ok: true},
		{text: "P0D", want: 0, ok: true},
		{text: "PT9999999999999999H", want: 0, ok: false},
		{text: "PT1000000000000000000000S", want: 0, ok: false},
		{text: "P106751DT23H47M16S", want: 106751*24*time.Hour + 23*time.Hour + 47*time.Minute + 16*time.Second, ok: true},
		{text: "P106751DT23H47M17S", want: 0, ok: false},
		{text: "4:13", want: 0, ok: false},
		{text: "", want: 0, ok: false},
	}

	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()

			got, ok := parseDuration(tc.text)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}
