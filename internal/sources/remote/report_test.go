// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// reportedAt is when the plays the report tests send started.
var reportedAt = time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)

// TestSubsonicReports covers a Subsonic server's play reports: now playing as a scrobble that
// is no submission, a play as a submission at the time the play started, nothing for a stop,
// and a song the server does not have as unknown.
func TestSubsonicReports(t *testing.T) {
	t.Parallel()

	server, count := subsonicBrowser(t, subsonicCatalog{albums: 2})
	ctx := t.Context()
	play := &sources.Play{At: reportedAt, Ref: "s1-2", Title: "Song 1-2", Position: time.Minute, Length: time.Minute}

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

	missing := &sources.Play{At: reportedAt, Ref: "s9-1", Title: "", Position: 0, Length: 0}
	require.ErrorIs(t, server.ReportPlayed(ctx, missing), sources.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportPlaying(ctx, missing), subsonic.ErrNotFound)
}

// TestJellyfinReports covers a Jellyfin server's play reports: now playing as progress, a play
// as the mark-played call with the time it started, a stop with its position, never the start
// report that counts a play at once, and an item the server does not have as unknown.
func TestJellyfinReports(t *testing.T) {
	t.Parallel()

	server, count := jellyfinBrowser(t, jellyfinCatalog{albums: 1}, jellyfinToken)
	ctx := t.Context()
	play := &sources.Play{At: reportedAt, Ref: "t0-1", Title: "Song 0-1", Position: 0, Length: time.Minute}

	require.NoError(t, server.ReportPlaying(ctx, play))
	require.NoError(t, server.ReportPlayed(ctx, play))

	play.Position = 45 * time.Second
	require.NoError(t, server.ReportStopped(ctx, play))

	assert.Equal(t, 1, count.calls("/Sessions/Playing/Progress"))
	assert.Equal(t, 1, count.calls("/Sessions/Playing/Stopped"))
	assert.Zero(t, count.calls("/Sessions/Playing"), "a start report counts a play at once")
	assert.Equal(t, []string{"datePlayed=2026-10-10T12%3A00%3A00Z&userId=" + jellyfinUser},
		count.sent("/UserPlayedItems/t0-1"))

	missing := &sources.Play{At: reportedAt, Ref: "t5-1", Title: "", Position: 0, Length: 0}
	require.ErrorIs(t, server.ReportPlayed(ctx, missing), sources.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportPlaying(ctx, missing), sources.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportStopped(ctx, missing), sources.ErrUnknownTrack)
}

// TestSignInReports covers the sign-in wrapper's play reports: a refused credential matches
// [sources.ErrSignIn], any other failure passes through as it is, and a report that works stays nil.
func TestSignInReports(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	play := &sources.Play{At: reportedAt, Ref: "s0-1", Title: "Song 0-1", Position: 0, Length: 0}

	refused, _ := subsonicBrowserWithKey(t, subsonicCatalog{albums: 1}, "wrong")
	wrapped := withSignIn(refused)

	for name, report := range map[string]func() error{
		"playing": func() error { return wrapped.ReportPlaying(ctx, play) },
		"played":  func() error { return wrapped.ReportPlayed(ctx, play) },
	} {
		require.ErrorIs(t, report(), sources.ErrSignIn, name)
	}

	require.NoError(t, wrapped.ReportStopped(ctx, play))

	working, _ := subsonicBrowser(t, subsonicCatalog{albums: 1})

	err := withSignIn(working).ReportPlayed(ctx, &sources.Play{
		At: reportedAt, Ref: "s4-1", Title: "", Position: 0,
		Length: 0,
	})
	require.ErrorIs(t, err, sources.ErrUnknownTrack)
	require.NotErrorIs(t, err, sources.ErrSignIn, "an unknown track needs no new sign-in")
	require.NoError(t, withSignIn(working).ReportPlayed(ctx, play))
}

// playReport answers a progress or stop report that names a track and its position, as
// Jellyfin needs for a stop to count no play, or 400 for one that does not.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (c jellyfinCatalog) playReport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ItemID        string `json:"ItemId"`        //nolint:tagliatelle // The Jellyfin wire format.
		PositionTicks *int64 `json:"PositionTicks"` //nolint:tagliatelle // The Jellyfin wire format.
	}

	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil || body.PositionTicks == nil || r.Method != http.MethodPost {
		http.Error(w, "a report names the item and its position", http.StatusBadRequest)

		return
	}

	c.known(w, body.ItemID)
}

// known answers 204 for one of the numbered albums' tracks, or 404 for any other item.
//
// Parameters:
//   - w: the response.
//   - id: the item ID.
func (c jellyfinCatalog) known(w http.ResponseWriter, id string) {
	track, isTrack := strings.CutPrefix(id, "t")
	album, _, _ := strings.Cut(track, "-")

	number, err := strconv.Atoi(album)
	if err != nil || !isTrack || number < 0 || number >= c.albums {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}
