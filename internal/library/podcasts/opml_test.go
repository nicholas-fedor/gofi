// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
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

// TestShareable covers the podcasts a list holds by default: the public ones, while a private
// podcast and a row that still holds an address with credentials are left out and counted.
func TestShareable(t *testing.T) {
	t.Parallel()

	all := []Podcast{
		{Title: "Public", FeedURL: "https://feeds.example/public.xml"},
		{Title: "Private", FeedURL: "https://feeds.example/private.xml#0123456789abcdef", Private: true},
		{Title: "Legacy", FeedURL: "https://feeds.example/legacy.xml?auth=" + testToken},
	}

	public, left := Shareable(all)
	assert.Equal(t, 2, left)
	require.Len(t, public, 1)
	assert.Equal(t, "Public", public[0].Title)
}

// TestRevealed covers a list the user asks to hold the private feeds: each private podcast gets
// its full address from the secrets store, a row that holds its own keeps it, the podcasts given
// stay as they were, and a missing item fails naming the podcast without an address.
func TestRevealed(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	creds := secretstest.NewMemory()
	require.NoError(t, creds.Set(ctx, FeedItem(2), secrets.New("https://feeds.example/private.xml?auth="+testToken)))

	all := []Podcast{
		{ID: 1, Title: "Public", FeedURL: "https://feeds.example/public.xml"},
		{ID: 2, Title: "Private", FeedURL: "https://feeds.example/private.xml#0123456789abcdef", Private: true},
	}

	revealed, err := Revealed(ctx, creds, all)
	require.NoError(t, err)
	assert.Equal(t, "https://feeds.example/public.xml", revealed[0].FeedURL)
	assert.Equal(t, "https://feeds.example/private.xml?auth="+testToken, revealed[1].FeedURL)
	assert.Equal(t, "https://feeds.example/private.xml#0123456789abcdef", all[1].FeedURL)

	_, err = Revealed(ctx, secretstest.NewMemory(), all)
	require.ErrorIs(t, err, secrets.ErrNotFound)
	assert.Contains(t, err.Error(), "Private")
}

// TestOPMLFile covers a subscription list file: created readable by the owner only, replaced by
// a shorter list, which leaves a file others could read readable by the owner only, and read
// back with the same feeds, while a file that is missing and a directory that is missing fail.
func TestOPMLFile(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "podcasts.opml")
	long := make([]Podcast, 0, 20)

	for i := range 20 {
		long = append(long, Podcast{Title: strings.Repeat("Long ", i+1), FeedURL: "https://feeds.example/long"})
	}

	require.NoError(t, WriteOPMLFile(path, long, now))

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(fileMode), info.Mode().Perm(), "no one else reads it")

	require.NoError(t, os.Chmod(path, 0o644))
	require.NoError(t, WriteOPMLFile(path, []Podcast{
		{Title: "Song Exploder", FeedURL: "https://feeds.example/song-exploder"},
	}, now))

	info, err = os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(fileMode), info.Mode().Perm(), "a file others could read no longer lets them")

	feeds, err := ReadOPMLFile(path)
	require.NoError(t, err)
	assert.Equal(t, []Outline{{Title: "Song Exploder", URL: "https://feeds.example/song-exploder"}}, feeds)

	_, err = ReadOPMLFile(path + ".missing")
	require.ErrorIs(t, err, os.ErrNotExist)

	require.ErrorIs(t, WriteOPMLFile(filepath.Join(t.TempDir(), "missing", "list.opml"), nil, now), os.ErrNotExist)
}
