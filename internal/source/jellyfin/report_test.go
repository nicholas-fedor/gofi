// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// TestServerArt covers an album's primary image at most [source.ArtSize] pixels a side, and a 404
// or an empty ID as no cover art.
func TestServerArt(t *testing.T) {
	t.Parallel()

	server, count := connected(t, jellyfintest.Catalog{Albums: 2}, jellyfintest.CatalogToken)

	checkArt(t, server, []artCase{
		{album: "j1", want: jellyfintest.CatalogCover("j1"), wantType: "image/jpeg"},
		{album: "j5", wantErr: api.ErrNotFound, noArt: true},
		{album: "", wantErr: api.ErrNotFound, noArt: true},
	})
	assert.Equal(t, 2, count.total(), "an empty ID sends no request")
}

// TestServerReports covers a Jellyfin server's play reports.
//
// Now playing goes as progress, a play as the mark-played call with the time it started, and a stop
// with its position. The start report is never sent because it counts a play at once. An item the
// server does not have is unknown.
func TestServerReports(t *testing.T) {
	t.Parallel()

	server, count := connected(t, jellyfintest.Catalog{Albums: 1}, jellyfintest.CatalogToken)
	ctx := t.Context()
	play := &source.Play{At: reportedAt, Ref: "t0-1", Title: "Song 0-1", Position: 0, Length: time.Minute}

	require.NoError(t, server.ReportPlaying(ctx, play))
	require.NoError(t, server.ReportPlayed(ctx, play))

	play.Position = 45 * time.Second
	require.NoError(t, server.ReportStopped(ctx, play))

	assert.Equal(t, 1, count.calls("/Sessions/Playing/Progress"))
	assert.Equal(t, 1, count.calls("/Sessions/Playing/Stopped"))
	assert.Zero(t, count.calls("/Sessions/Playing"), "a start report counts a play at once")
	assert.Equal(t, []string{"datePlayed=2026-10-10T12%3A00%3A00Z&userId=" + jellyfintest.CatalogUserID},
		count.sent("/UserPlayedItems/t0-1"))

	missing := &source.Play{At: reportedAt, Ref: "t5-1", Title: "", Position: 0, Length: 0}
	require.ErrorIs(t, server.ReportPlayed(ctx, missing), source.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportPlaying(ctx, missing), source.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportStopped(ctx, missing), source.ErrUnknownTrack)
}

// TestServerPlayCount covers a track's play count and last play from the user's data of the item,
// which the server keeps for the signed-in user. A track never played has no last play, and an item
// the server does not have is unknown.
func TestServerPlayCount(t *testing.T) {
	t.Parallel()

	played, err := time.Parse(time.RFC3339Nano, jellyfintest.CatalogPlayed)
	require.NoError(t, err)

	// tests lists the items asked for and what PlayCount returns for each.
	tests := []struct {
		// wantErr is the error PlayCount returns, or nil.
		wantErr error
		// name names the case.
		name string
		// ref is the item's ID.
		ref string
		// want is the count PlayCount returns.
		want catalog.PlayCount
	}{
		{name: "played", ref: "t2-1", want: catalog.PlayCount{Last: played, Count: 2}},
		{name: "never played", ref: "t0-2", want: catalog.PlayCount{}},
		{name: "unknown item", ref: "t5-1", wantErr: source.ErrUnknownTrack},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, jellyfintest.Catalog{Albums: 3}, jellyfintest.CatalogToken)

			got, err := server.PlayCount(t.Context(), &catalog.Track{Source: serverKey, Ref: tt.ref, Title: "Song"})
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, []string{"userId=" + jellyfintest.CatalogUserID},
				count.sent("/UserItems/"+tt.ref+"/UserData"))
		})
	}
}
