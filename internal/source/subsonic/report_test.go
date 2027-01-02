// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// TestServerArt covers an album's cover through getCoverArt at [source.ArtSize] pixels. The cover
// is read whole, because the call's timeout ends when the call returns. The server's not found
// error and an empty image count as no cover art.
func TestServerArt(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 2})

	checkArt(t, server, []artCase{
		{album: "al1", want: subsonictest.CatalogCover("al1"), wantType: "image/png"},
		{album: "al9", wantErr: api.ErrNotFound, noArt: true},
		{album: "empty", wantErr: httpx.ErrEmptyImage, noArt: true},
	})
	assert.Equal(t, 3, count.calls("/rest/getCoverArt"))
}

// TestServerReports covers a Subsonic server's play reports. Now playing goes as a scrobble that is
// no submission, and a play as a submission at the time the play started. A stop sends nothing, and
// a song the server does not have is unknown.
func TestServerReports(t *testing.T) {
	t.Parallel()

	server, count := connected(t, subsonictest.Catalog{Albums: 2})
	ctx := t.Context()
	play := &source.Play{At: reportedAt, Ref: "s1-2", Title: "Song 1-2", Position: time.Minute, Length: time.Minute}

	require.NoError(t, server.ReportPlaying(ctx, play))
	require.NoError(t, server.ReportPlayed(ctx, play))
	require.NoError(t, server.ReportStopped(ctx, play))

	sent := count.sent("/rest/scrobble")
	require.Len(t, sent, 2, "a stop sends nothing")

	playing, err := url.ParseQuery(sent[0])
	require.NoError(t, err)
	assert.Equal(t, "s1-2", playing.Get("id"))
	assert.Equal(t, "false", playing.Get("submission"))
	assert.False(t, playing.Has("time"))

	played, err := url.ParseQuery(sent[1])
	require.NoError(t, err)
	assert.Equal(t, "true", played.Get("submission"))
	assert.Equal(t, "1791633600000", played.Get("time"), "the play keeps the time it started")

	missing := &source.Play{At: reportedAt, Ref: "s9-1", Title: "", Position: 0, Length: 0}
	require.ErrorIs(t, server.ReportPlayed(ctx, missing), source.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportPlaying(ctx, missing), api.ErrNotFound)
}

// TestReportPlayedEdited covers a play report to the server of a source that was edited. The play counts for a
// song with its title or its length. The play of another song, or of one the server does not have, is unknown,
// and the server's play counts stay as they were. An unknown length matches no other. A play streamed since the
// edit goes with no question.
func TestReportPlayedEdited(t *testing.T) {
	t.Parallel()

	// Song 1-2 lasts a minute on the fake server.
	tests := []struct {
		// wantErr is the error the report returns, or nil.
		wantErr error
		// name names the case.
		name string
		// ref is the play's song ID.
		ref string
		// title is the title of the song that played.
		title string
		// length is the length of the song that played.
		length time.Duration
		// revision is the source's revision when it streamed the play. The server is that of revision 2.
		revision int64
		// lookups is how many times the server is asked for the song.
		lookups int
		// scrobbles is how many plays the server is told of.
		scrobbles int
	}{
		{
			name: "the same song", revision: 1, ref: "s1-2", title: "Song 1-2", length: time.Minute,
			lookups: 1, scrobbles: 1,
		},
		{
			name: "another length", revision: 1, ref: "s1-2", title: "Song 1-2", length: 3 * time.Minute,
			lookups: 1, scrobbles: 1,
		},
		{
			name: "another title", revision: 1, ref: "s1-2", title: "Song", length: time.Minute + time.Second,
			lookups: 1, scrobbles: 1,
		},
		{
			name: "another song", revision: 1, ref: "s1-2", title: "Angel", length: 3 * time.Minute,
			wantErr: source.ErrUnknownTrack, lookups: 1,
		},
		{
			name: "no such song", revision: 1, ref: "s9-1", title: "Angel", length: time.Minute,
			wantErr: source.ErrUnknownTrack, lookups: 1,
		},
		{
			name: "another song of unknown length", revision: 1, ref: "s1-2", title: "Angel",
			wantErr: source.ErrUnknownTrack, lookups: 1,
		},
		{
			name: "the same song of unknown length", revision: 1, ref: "s1-2", title: "Song 1-2",
			lookups: 1, scrobbles: 1,
		},
		{
			name: "after the edit", revision: 2, ref: "s1-2", title: "Angel", length: 3 * time.Minute,
			scrobbles: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{Albums: 2})
			server.revision = 2

			err := server.ReportPlayed(t.Context(), &source.Play{
				At: reportedAt, Ref: tt.ref, Title: tt.title, Position: 0, Length: tt.length, Revision: tt.revision,
			})
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.scrobbles, count.calls("/rest/scrobble"))
			assert.Equal(t, tt.lookups, count.calls("/rest/getSong"))
		})
	}
}

// TestReportsSignIn covers a server's play reports failing. A refused credential matches
// [source.ErrSignIn], and an unknown track does not. A report that works returns nil.
func TestReportsSignIn(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	play := &source.Play{At: reportedAt, Ref: "s0-1", Title: "Song 0-1", Position: 0, Length: 0}

	refused, _ := connectedWithKey(t, subsonictest.Catalog{Albums: 1}, "wrong")

	for name, report := range map[string]func() error{
		"playing": func() error { return refused.ReportPlaying(ctx, play) },
		"played":  func() error { return refused.ReportPlayed(ctx, play) },
	} {
		require.ErrorIs(t, report(), source.ErrSignIn, name)
	}

	require.NoError(t, refused.ReportStopped(ctx, play))

	working, _ := connected(t, subsonictest.Catalog{Albums: 1})

	err := working.ReportPlayed(ctx, &source.Play{
		At: reportedAt, Ref: "s4-1", Title: "", Position: 0,
		Length: 0,
	})
	require.ErrorIs(t, err, source.ErrUnknownTrack)
	require.NotErrorIs(t, err, source.ErrSignIn, "an unknown track needs no new sign-in")
	require.NoError(t, working.ReportPlayed(ctx, play))
}

// TestServerPlayCount covers a song's play count through getSong.
//
// An OpenSubsonic server also says when the song was last played, and sends no date for a song
// never played. A plain Subsonic server says nothing of the last play. A song the server does not
// have is unknown.
func TestServerPlayCount(t *testing.T) {
	t.Parallel()

	played, err := time.Parse(time.RFC3339, subsonictest.CatalogPlayed)
	require.NoError(t, err)

	// tests lists the songs asked for, of a server with or without the OpenSubsonic extensions,
	// and what PlayCount returns for each.
	tests := []struct {
		// wantErr is the error PlayCount returns, or nil.
		wantErr error
		// name names the case.
		name string
		// ref is the song's ID.
		ref string
		// want is the count PlayCount returns.
		want catalog.PlayCount
		// open reports whether the server speaks OpenSubsonic.
		open bool
	}{
		{name: "open subsonic", ref: "s2-1", open: true, want: catalog.PlayCount{Last: played, Count: 2}},
		{name: "open subsonic never played", ref: "s0-2", open: true, want: catalog.PlayCount{}},
		{name: "plain subsonic", ref: "s2-2", want: catalog.PlayCount{Count: 2}},
		{name: "unknown song", ref: "s9-1", wantErr: source.ErrUnknownTrack},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, subsonictest.Catalog{Albums: 3, OpenSubsonic: tt.open})

			got, err := server.PlayCount(t.Context(), &catalog.Track{Source: serverKey, Ref: tt.ref, Title: "Song"})
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, []string{"id=" + tt.ref}, idsOf(t, count.sent("/rest/getSong")))
		})
	}
}

// idsOf returns the song ID each of the sent queries names, as id=<ID>.
//
// Parameters:
//   - t: the test.
//   - sent: the sent queries.
//
// Returns:
//   - []string: the IDs, in order.
func idsOf(t *testing.T, sent []string) []string {
	t.Helper()

	ids := make([]string, 0, len(sent))

	for _, raw := range sent {
		query, err := url.ParseQuery(raw)
		require.NoError(t, err)

		ids = append(ids, "id="+query.Get("id"))
	}

	return ids
}

// TestSameLength covers the lengths of a song and a play. They are the same within 2 seconds, and an unknown one is
// the same as no other.
func TestSameLength(t *testing.T) {
	t.Parallel()

	assert.True(t, sameLength(time.Minute, time.Minute+lengthSlack))
	assert.False(t, sameLength(time.Minute, time.Minute+lengthSlack+time.Millisecond))
	assert.False(t, sameLength(0, time.Second))
	assert.False(t, sameLength(time.Second, 0))
	assert.False(t, sameLength(0, 0))
}
