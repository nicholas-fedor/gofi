// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// TestServerReports covers a Plex server's play reports of a listed track, whose Ref is its
// rating key, so no search finds it. Now playing and the stop go out as timeline reports at the
// track's start. A play goes out as a scrobble of the track's rating key.
func TestServerReports(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{1, 0})
	ctx := t.Context()

	tracks, err := server.AlbumTracks(ctx, "320")
	require.NoError(t, err)
	require.NotEmpty(t, tracks)

	play := &source.Play{
		At: reportedAt, Ref: tracks[0].Ref, Title: tracks[0].Title, Position: 30 * time.Second, Length: time.Minute,
	}

	require.NoError(t, server.ReportPlaying(ctx, play))
	require.NoError(t, server.ReportPlayed(ctx, play))
	require.NoError(t, server.ReportStopped(ctx, play))

	assert.Zero(t, count.calls("/hubs/search"), "the track needs no lookup")
	assert.Equal(t, []string{
		"duration=60000&key=%2Flibrary%2Fmetadata%2F330&ratingKey=330&state=playing&time=0",
		"duration=60000&key=%2Flibrary%2Fmetadata%2F330&ratingKey=330&state=stopped&time=0",
	}, count.sent("/:/timeline"))
	assert.Equal(t, []string{"identifier=com.plexapp.plugins.library&key=330"}, count.sent("/:/scrobble"))
}

// TestServerReportsUnknown covers a track no search by its title turns up with its file: every
// report is unknown and sends nothing to the timeline or the scrobble.
func TestServerReportsUnknown(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{1, 0})
	ctx := t.Context()
	play := &source.Play{
		At: reportedAt, Ref: "/library/parts/999/1/file.flac", Title: "Track 3-0-1", Position: 0, Length: 0,
	}

	require.ErrorIs(t, server.ReportPlaying(ctx, play), source.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportPlayed(ctx, play), source.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportStopped(ctx, play), source.ErrUnknownTrack)

	assert.Zero(t, count.calls("/:/timeline"))
	assert.Zero(t, count.calls("/:/scrobble"))
}

// TestServerPlayCount covers a track's play count and last play from its own metadata. A track
// never played has neither, as Plex leaves both out. A Ref saved as a file's part key is found by
// a search for its title in each music library. A track the server does not have is unknown, by rating key or by part
// key.
func TestServerPlayCount(t *testing.T) {
	t.Parallel()

	viewed := time.Unix(plextest.LastViewed, 0)

	// tests lists the tracks asked for and what PlayCount returns for each.
	tests := []struct {
		// wantErr is the error PlayCount returns, or nil.
		wantErr error
		// name names the case.
		name string
		// ref and title are the track's.
		ref, title string
		// want is the count PlayCount returns.
		want catalog.PlayCount
		// searches is how many searches PlayCount sends.
		searches int
	}{
		{name: "played twice", ref: "334", title: "Track 3-2-1", want: catalog.PlayCount{Last: viewed, Count: 2}},
		{name: "played once", ref: "332", title: "Track 3-1-1", want: catalog.PlayCount{Last: viewed, Count: 1}},
		{name: "never played", ref: "330", title: "Track 3-0-1", want: catalog.PlayCount{}},
		{
			name: "part key", ref: "/library/parts/333/1/file.flac", title: "Track 3-1-2",
			want: catalog.PlayCount{Last: viewed, Count: 1}, searches: 2,
		},
		{name: "unknown rating key", ref: "3999", title: "Gone", wantErr: source.ErrUnknownTrack},
		{
			name: "unknown part key", ref: "/library/parts/999/1/file.flac", title: "Track 3-0-1",
			wantErr: source.ErrUnknownTrack, searches: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 0})

			got, err := server.PlayCount(t.Context(), &catalog.Track{Source: plexKey, Ref: tt.ref, Title: tt.title})
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.searches, count.calls("/hubs/search"))
		})
	}
}

// TestServerArt covers an album's thumbnail, a track without one as no cover art, and a ref that
// is not a Plex key as a failure that sends no request.
func TestServerArt(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 0})

	checkArt(t, server, []artCase{
		{album: "320", want: plextest.Thumb("320"), wantType: "image/png"},
		{album: "330", wantErr: pms.ErrNotFound, noArt: true},
		{album: "../320", wantText: badKey, noArt: false},
	})
	assert.Equal(t, 2, count.calls("/library/metadata/320/thumb")+count.calls("/library/metadata/330/thumb"))
}
