// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipctest

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// playedFeed is a podcast of two episodes, the newest first.
const playedFeed = `<?xml version="1.0"?><rss version="2.0"><channel><title>Song Exploder</title>
<itunes:author xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd">Hrishikesh Hirway</itunes:author>
<item><title>Kerala</title><guid>k</guid><pubDate>Fri, 09 Oct 2026 07:00:00 GMT</pubDate>
<enclosure url="https://cdn.example/k.mp3" type="audio/mpeg"/></item>
<item><title>Hyperballad</title><guid>h</guid><pubDate>Fri, 02 Oct 2026 07:00:00 GMT</pubDate>
<enclosure url="https://cdn.example/h.mp3" type="audio/mpeg"/></item>
</channel></rss>`

// TestPlayed covers the item a podcast play hands the player, for an episode named by its title
// and one named by its number.
//
// Each item refers to the episode by its ID and to the podcast by the podcast's ID.
func TestPlayed(t *testing.T) {
	t.Parallel()

	feed := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, _ *http.Request) {
		resp.Header().Set("Content-Type", "application/rss+xml")
		_, _ = resp.Write([]byte(playedFeed))
	}))
	t.Cleanup(feed.Close)

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	podcast, err := podcasts.NewLibrary(db, httpx.NewClient()).Add(t.Context(), feed.URL)
	require.NoError(t, err)

	episodes, err := podcasts.Episodes(t.Context(), db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 2)

	want := queue.Item{
		Source: source.PodcastKey, Ref: strconv.FormatInt(episodes[1].ID, 10), Title: "Hyperballad",
		Artist: "Hrishikesh Hirway", Album: "Song Exploder", AlbumRef: strconv.FormatInt(podcast.ID, 10), Genre: "",
		From: catalog.Origin{Source: "", Ref: ""}, Format: audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 0},
		Gain: audio.Gain{}, Year: 2026, Disc: 0, Number: 0, TrackCount: 0, Duration: time.Duration(0),
	}

	assert.Equal(t, want, Played(t, db, "exploder", "Hyperballad"))
	assert.Equal(t, want, Played(t, db, "Song Exploder", "2"))
}
