// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// exportedOPML is a subscription list as another podcast app exports it: feeds at the top and in
// a folder, one named twice, one without an address and one of another scheme.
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

// TestReadOPML covers reading another app's subscription list: the feeds of every folder, each
// once, titled by their title or else their text, without the outlines that name no feed gofi
// fetches.
func TestReadOPML(t *testing.T) {
	t.Parallel()

	feeds, err := ReadOPML(strings.NewReader(exportedOPML))
	require.NoError(t, err)

	assert.Equal(t, []Outline{
		{Title: "Song Exploder", URL: "https://feeds.example/song-exploder"},
		{Title: "Radiolab Podcast", URL: "https://feeds.example/radiolab"},
	}, feeds)
}

// TestReadOPMLRefuses covers lists gofi cannot import: one without feeds and a document that is
// not XML.
func TestReadOPMLRefuses(t *testing.T) {
	t.Parallel()

	_, err := ReadOPML(strings.NewReader(`<opml version="2.0"><body><outline text="Folder"/></body></opml>`))
	require.ErrorIs(t, err, ErrNoFeeds)

	_, err = ReadOPML(strings.NewReader("not xml"))
	require.Error(t, err)
}

// TestOPMLRoundTrip covers writing the podcasts as a subscription list: other apps read it, and
// reading it back gives the same feeds with their full addresses, in order.
func TestOPMLRoundTrip(t *testing.T) {
	t.Parallel()

	podcasts := []Podcast{
		{Title: "Song Exploder & Friends", FeedURL: "https://feeds.example/se?token=abc"},
		{Title: `Radio "Lab"`, FeedURL: "https://feeds.example/radiolab"},
	}

	var out bytes.Buffer

	require.NoError(t, WriteOPML(&out, podcasts, time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)))
	assert.Contains(t, out.String(), `<?xml version="1.0" encoding="UTF-8"?>`)
	assert.Contains(t, out.String(), `<dateCreated>Sat, 10 Oct 2026 12:00:00 UTC</dateCreated>`)
	assert.Contains(t, out.String(), `type="rss"`)

	feeds, err := ReadOPML(&out)
	require.NoError(t, err)
	assert.Equal(t, []Outline{
		{Title: "Song Exploder & Friends", URL: "https://feeds.example/se?token=abc"},
		{Title: `Radio "Lab"`, URL: "https://feeds.example/radiolab"},
	}, feeds)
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
