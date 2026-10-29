// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// at is the time the test snapshots hold.
var at = time.UnixMilli(1_760_000_000_000)

// queued returns a queue entry of a track on a Subsonic server.
func queued(id uint64, title string) playback.Entry {
	return playback.Entry{
		Item: playback.Item{
			Source: "subsonic:3", Ref: "tr-" + title, Title: title, Artist: "Massive Attack", Album: "Mezzanine",
			AlbumRef: "al-1", Year: 1998, Duration: 6 * time.Minute,
		},
		ID: id,
	}
}

// coverAt finds every cover in one file, whose name needs escaping in a URL.
func coverAt(string, string) (string, bool) { return "/cache/gofi/art/mezzanine cover.jpg", true }

// TestSnapshotOf covers the snapshot of:
//   - a playing track with its cover, year, source and the three entries after it.
//   - a live stream whose on-air title stands as the title.
//   - an entry that opens or redials, which does not advance.
//   - a stopped player with nothing current.
func TestSnapshotOf(t *testing.T) {
	t.Parallel()

	queue := []playback.Entry{
		queued(1, "Angel"), queued(2, "Dissolved Girl"), queued(3, "Man Next Door"), queued(4, "Black Milk"),
		queued(5, "Mezzanine"), queued(6, "Group Four"),
	}
	playing := playback.State{
		Queue: queue, Current: 2, Position: 127 * time.Second, Volume: 0.7, Status: playback.StatusPlaying,
		Repeat: playback.RepeatAll, Shuffle: true,
	}

	snap := snapshotOf(&playing, coverAt, at, true)

	require.NotNil(t, snap.Track)
	assert.Equal(t, track{
		Title: "Dissolved Girl", Artist: "Massive Attack", Album: "Mezzanine", Source: "Subsonic",
		ArtURL: "file:///cache/gofi/art/mezzanine%20cover.jpg", Year: 1998,
	}, *snap.Track)
	assert.Equal(t, []entry{
		{Title: "Man Next Door", Artist: "Massive Attack"},
		{Title: "Black Milk", Artist: "Massive Attack"},
		{Title: "Mezzanine", Artist: "Massive Attack"},
	}, snap.UpNext)
	assert.Equal(t, snapshot{
		Track: snap.Track, Status: "playing", Repeat: "all", UpNext: snap.UpNext, Version: 1, PositionMs: 127_000,
		DurationMs: 360_000, AtMs: at.UnixMilli(), Volume: 0.7, Advancing: true, Loading: false, Shuffle: true,
		CanOpen: true, CanQuit: true,
	}, snap)

	radio := playback.State{
		Queue:   []playback.Entry{{Item: playback.Item{Source: "radio", Title: "SomaFM Groove Salad"}, ID: 9}},
		Current: 9, StreamTitle: "Bonobo - Kerala", Status: playback.StatusPlaying, Reconnecting: true,
	}
	snap = snapshotOf(&radio, coverAt, at, false)

	require.NotNil(t, snap.Track)
	assert.Equal(t, "Bonobo - Kerala", snap.Track.Title)
	assert.Equal(t, "SomaFM Groove Salad", snap.Track.Artist)
	assert.Equal(t, "Internet radio", snap.Track.Source)
	assert.Empty(t, snap.Track.ArtURL, "a station has no album")
	assert.False(t, snap.Advancing, "a redialing stream does not advance")
	assert.False(t, snap.CanOpen)

	playing.Loading = true
	assert.False(t, snapshotOf(&playing, nil, at, true).Advancing, "an opening entry does not advance")

	stopped := playback.State{Queue: queue, Current: 0, Status: playback.StatusStopped, Volume: 1}
	snap = snapshotOf(&stopped, coverAt, at, true)

	assert.Nil(t, snap.Track)
	assert.Equal(t, "stopped", snap.Status)
	assert.Len(t, snap.UpNext, 3)
}

// TestSnapshotJSON covers the names the plasmoid reads, and an empty Up next as an empty list
// rather than null.
func TestSnapshotJSON(t *testing.T) {
	t.Parallel()

	snap := snapshotOf(&playback.State{Volume: 1}, nil, at, false)

	text, err := snap.encode()
	require.NoError(t, err)

	var fields map[string]any

	require.NoError(t, json.Unmarshal([]byte(text), &fields))

	for _, name := range []string{
		"v", "status", "track", "positionMs", "durationMs", "atMs", "volume", "advancing", "loading", "shuffle",
		"repeat", "upNext", "canOpen", "canQuit",
	} {
		assert.Contains(t, fields, name)
	}

	assert.Equal(t, []any{}, fields["upNext"])
	assert.Nil(t, fields["track"])
}

// TestArtURL covers the cases that give no URL:
//   - a cover without a finder.
//   - an item without an album.
//   - a cover not on disk.
//   - a relative path.
func TestArtURL(t *testing.T) {
	t.Parallel()

	item := queued(1, "Angel").Item
	noAlbum := item
	noAlbum.AlbumRef = ""

	assert.Empty(t, artURL(&item, nil))
	assert.Empty(t, artURL(&noAlbum, coverAt))
	assert.Empty(t, artURL(&item, func(string, string) (string, bool) { return "", false }))
	assert.Empty(t, artURL(&item, func(string, string) (string, bool) { return "art/cover.jpg", true }))
}
