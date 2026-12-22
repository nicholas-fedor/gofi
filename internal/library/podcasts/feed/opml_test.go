// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package feed

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// exportedOPML is a subscription list as another podcast app exports it, with feeds at the top and
// in a folder. One feed is named twice, one has no address, and one is of another scheme.
const exportedOPML = `<?xml version="1.0" encoding="utf-8"?>
<opml version="1.0">
  <head><title>Podcasts</title></head>
  <body>
    <outline text="Song Exploder" type="rss" xmlUrl="https://feeds.example/song-exploder"/>
    <outline text="Music">
      <outline text="Radiolab" title="Radiolab Podcast" type="rss" xmlUrl="https://feeds.example/radiolab"/>
      <outline text="Again" type="rss" xmlUrl="https://feeds.example/song-exploder"/>
      <outline text="No address" type="rss"/>
      <outline text="Local" type="rss" xmlUrl="file:///home/me/feed.xml"/>
    </outline>
  </body>
</opml>`

// TestReadOPML covers reading another app's subscription list. It reads the feeds of every folder,
// each once, titled by their title, or else their text. The outlines that name no feed gofi fetches
// are left out.
func TestReadOPML(t *testing.T) {
	t.Parallel()

	feeds, err := readOPML(strings.NewReader(exportedOPML))
	require.NoError(t, err)

	assert.Equal(t, []Outline{
		{Title: "Song Exploder", URL: "https://feeds.example/song-exploder"},
		{Title: "Radiolab Podcast", URL: "https://feeds.example/radiolab"},
	}, feeds)
}

// TestReadOPMLRefuses covers lists gofi cannot import, which are one without feeds and a document
// that is not XML.
func TestReadOPMLRefuses(t *testing.T) {
	t.Parallel()

	_, err := readOPML(strings.NewReader(`<opml version="2.0"><body><outline text="Folder"/></body></opml>`))
	require.ErrorIs(t, err, ErrNoFeeds)

	_, err = readOPML(strings.NewReader("not xml"))
	require.Error(t, err)
}

// TestOPMLRoundTrip covers writing feeds as a subscription list that other apps read. Reading it
// back gives the same feeds with their full addresses, in order.
func TestOPMLRoundTrip(t *testing.T) {
	t.Parallel()

	listed := []Outline{
		{Title: "Song Exploder & Friends", URL: "https://feeds.example/se?token=abc"},
		{Title: `Radio "Lab"`, URL: "https://feeds.example/radiolab"},
	}

	var out bytes.Buffer

	require.NoError(t, WriteOPML(&out, listed, time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)))
	assert.Contains(t, out.String(), `<?xml version="1.0" encoding="UTF-8"?>`)
	assert.Contains(t, out.String(), `<dateCreated>Sat, 10 Oct 2026 12:00:00 UTC</dateCreated>`)
	assert.Contains(t, out.String(), `type="rss"`)

	feeds, err := readOPML(&out)
	require.NoError(t, err)
	assert.Equal(t, listed, feeds)
}

// TestCollectDepth covers folders nested past the depth gofi reads, whose feeds are left out.
func TestCollectDepth(t *testing.T) {
	t.Parallel()

	deep := opmlOutline{XMLURL: "https://feeds.example/deep"}
	for range maxDepth {
		deep = opmlOutline{Text: "Folder", Outlines: []opmlOutline{deep}}
	}

	found := 0

	collect([]opmlOutline{deep}, 0, func(*opmlOutline) { found++ })
	assert.Zero(t, found)
}

// TestOPMLFile covers a subscription list file:
//   - it is created readable by the owner only.
//   - a shorter list replaces it and leaves a file others could read readable by the owner only.
//   - reading it back gives the same feeds.
//   - a file that is missing and a directory that is missing fail.
func TestOPMLFile(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "podcasts.opml")
	long := make([]Outline, 0, 20)

	for i := range 20 {
		long = append(long, Outline{Title: strings.Repeat("Long ", i+1), URL: "https://feeds.example/long"})
	}

	require.NoError(t, WriteOPMLFile(path, long, now))

	info, err := os.Stat(path)
	require.NoError(t, err)
	dirstest.AssertMode(t, fileMode, info, "no one else reads it")

	require.NoError(t, os.Chmod(path, 0o644))
	require.NoError(t, WriteOPMLFile(path, []Outline{
		{Title: "Song Exploder", URL: "https://feeds.example/song-exploder"},
	}, now))

	info, err = os.Stat(path)
	require.NoError(t, err)
	dirstest.AssertMode(t, fileMode, info, "a file others could read no longer lets them")

	feeds, err := ReadOPMLFile(path)
	require.NoError(t, err)
	assert.Equal(t, []Outline{{Title: "Song Exploder", URL: "https://feeds.example/song-exploder"}}, feeds)

	_, err = ReadOPMLFile(path + ".missing")
	require.ErrorIs(t, err, os.ErrNotExist)

	require.ErrorIs(t, WriteOPMLFile(filepath.Join(t.TempDir(), "missing", "list.opml"), nil, now), os.ErrNotExist)
}
