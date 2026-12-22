// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package feed

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// atomFeed is an Atom feed whose entries give their audio as enclosure links.
const atomFeed = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Atom Cast</title>
  <author><name>Ada</name></author>
  <logo>https://cdn.example/atom.png</logo>
  <entry>
    <title>First light</title>
    <id>urn:uuid:1</id>
    <updated>2026-10-01T12:00:00Z</updated>
    <link rel="enclosure" type="audio/ogg" length="1234" href="https://cdn.example/1.ogg"/>
    <summary>Plain &lt;b&gt;text&lt;/b&gt;</summary>
  </entry>
  <entry>
    <title>A link only</title>
    <id>urn:uuid:2</id>
    <link rel="alternate" href="https://cdn.example/2.html"/>
  </entry>
</feed>`

// TestParseFeedAtom covers an Atom feed:
//   - its title, author, and logo.
//   - an entry's enclosure link, with its type and length.
//   - an entry's update date, which stands for a publication date.
//   - an entry without audio is left out.
func TestParseFeedAtom(t *testing.T) {
	t.Parallel()

	parsed, err := parse(strings.NewReader(atomFeed))
	require.NoError(t, err)

	assert.Equal(t, "Atom Cast", parsed.Title)
	assert.Equal(t, "Ada", parsed.Author)
	assert.Equal(t, "https://cdn.example/atom.png", parsed.Image)
	require.Len(t, parsed.Items, 1)

	episode := parsed.Items[0]

	assert.Equal(t, "First light", episode.Title)
	assert.Equal(t, "urn:uuid:1", episode.GUID)
	assert.Equal(t, "audio/ogg", episode.EnclosureType)
	assert.Equal(t, int64(1234), episode.Size)
	assert.Equal(t, time.Date(2026, time.October, 1, 12, 0, 0, 0, time.UTC), episode.Published.UTC())
	assert.Equal(t, "Plain text", episode.Description)
}

// TestParseFeedFallbacks covers what the parser uses in place of what a feed leaves out:
//   - an item without a GUID is known by its enclosure address.
//   - an item without a title is known by its file name.
//   - a feed without an iTunes image shows its own image.
//
// Control characters in the feed's text are dropped.
func TestParseFeedFallbacks(t *testing.T) {
	t.Parallel()

	parsed, err := parse(strings.NewReader(`<rss version="2.0"><channel>
		<title>Odd` + "\x1b[31m" + ` Show</title>
		<image><url>https://cdn.example/rss.png</url></image>
		<author>someone</author>
		<item><enclosure url="https://cdn.example/files/ep-12.mp3" type="audio/mpeg"/></item>
		<item><title>Untyped</title><enclosure url="https://cdn.example/files/ep-13.m4a"/></item>
		<item><title>Video</title><enclosure url="https://cdn.example/files/ep-14.mp4" type="video/mp4"/></item>
		<item><title>Unsafe</title><enclosure url="file:///etc/passwd" type="audio/mpeg"/></item>
	</channel></rss>`))
	require.NoError(t, err)

	assert.NotContains(t, parsed.Title, "\x1b", "no escape reaches the terminal")
	assert.Contains(t, parsed.Title, "Show")
	assert.Equal(t, "https://cdn.example/rss.png", parsed.Image)
	require.Len(t, parsed.Items, 2)
	assert.Equal(t, "ep-12", parsed.Items[0].Title)
	assert.Equal(t, "https://cdn.example/files/ep-12.mp3", parsed.Items[0].GUID)
	assert.True(t, parsed.Items[0].Published.IsZero())
	assert.Equal(t, "Untyped", parsed.Items[1].Title)
	assert.Empty(t, parsed.Items[1].EnclosureType)
}

// TestParseFeedRefuses covers documents that are not a feed, such as the JSON answer of another
// service and a web page.
func TestParseFeedRefuses(t *testing.T) {
	t.Parallel()

	for _, document := range []string{
		"", "{not a feed", `{"error":"not found"}`, "<!DOCTYPE html><html><body>A show</body></html>",
	} {
		_, err := parse(strings.NewReader(document))
		require.ErrorIs(t, err, ErrNotFeed, document)
	}
}

// TestCountTags covers counting the tags of a feed. The tags inside CDATA sections and an
// unclosed one are left out. It also covers counting the items and entries among the tags.
func TestCountTags(t *testing.T) {
	t.Parallel()

	for doc, want := range map[string][2]int{
		"":                      {0, 0},
		"<rss><channel/></rss>": {3, 0},
		"<d><![CDATA[<p>notes</p><b>x</b>]]></d>":      {2, 0},
		"<d>a &lt; b</d>":                              {2, 0},
		"<d><![CDATA[<p>never closed":                  {1, 0},
		"<a><![CDATA[]]><![CDATA[<x>]]></a><b></b>":    {4, 0},
		"<item><title/></item><item\n a=\"1\"></item>": {5, 2},
		"<entry/><items><itemx><![CDATA[<item>]]>":     {3, 1},
		"<item": {1, 1},
	} {
		tags, items := countTags([]byte(doc))
		assert.Equal(t, want, [2]int{tags, items}, doc)
	}
}

// TestFetchFeed covers fetching a feed:
//   - a first fetch sends no validators and keeps the ones the server sends.
//   - a fetch that sends them back gets no feed when it has not changed.
//   - a feed over the size, tag, or episode limit is refused.
//   - a server that says a feed fetched without validators did not change is refused, since there
//     is no feed to fall back on.
func TestFetchFeed(t *testing.T) {
	t.Parallel()

	feeds := newFeedServer(t, rssFeed)
	client := httpx.NewClient()
	none := Validators{ETag: "", LastModified: ""}

	first, err := Fetch(t.Context(), client, feeds.URL(), none, httpx.Redact)
	require.NoError(t, err)
	require.NotNil(t, first.Feed)
	assert.Equal(t, Validators{ETag: `"v1"`, LastModified: lastModified}, first.Validators)

	again, err := Fetch(t.Context(), client, feeds.URL(), first.Validators, httpx.Redact)
	require.NoError(t, err)
	assert.Nil(t, again.Feed)
	assert.Equal(t, first.Validators, again.Validators)

	huge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte(" "), maxFeed+1))
	}))
	t.Cleanup(huge.Close)

	_, err = Fetch(t.Context(), client, huge.URL, none, httpx.Redact)
	require.ErrorIs(t, err, ErrNotFeed)

	tags := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<rss xmlns:x="x"><channel>`))
		_, _ = w.Write(bytes.Repeat([]byte(`<x:a/>`), maxTags))
	}))
	t.Cleanup(tags.Close)

	_, err = Fetch(t.Context(), client, tags.URL, none, httpx.Redact)
	require.ErrorIs(t, err, ErrNotFeed)
	require.ErrorContains(t, err, "tags")

	items := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<rss><channel>`))
		_, _ = w.Write(bytes.Repeat([]byte(`<item/>`), maxItems+1))
	}))
	t.Cleanup(items.Close)

	_, err = Fetch(t.Context(), client, items.URL, none, httpx.Redact)
	require.ErrorIs(t, err, ErrNotFeed)
	require.ErrorContains(t, err, "episodes")

	unchanged := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotModified)
	}))
	t.Cleanup(unchanged.Close)

	_, err = Fetch(t.Context(), client, unchanged.URL, none, httpx.Redact)
	require.ErrorIs(t, err, ErrFeedRefused)

	_, err = Fetch(t.Context(), client, "http://[::1", none, httpx.Redact)
	require.Error(t, err)
}

// TestCheckURL covers the addresses a feed may have.
func TestCheckURL(t *testing.T) {
	t.Parallel()

	require.NoError(t, CheckURL("https://feeds.example/show.xml"))
	require.NoError(t, CheckURL("http://192.168.1.5/feed"))
	require.ErrorIs(t, CheckURL("feeds.example/show.xml"), ErrBadURL)
	require.ErrorIs(t, CheckURL("file:///etc/passwd"), ErrBadURL)
	require.ErrorIs(t, CheckURL("http://"), ErrBadURL)
}

// TestFeedRequestUserAgent covers a feed request naming gofi and its version to the server.
func TestFeedRequestUserAgent(t *testing.T) {
	t.Parallel()

	req, err := feedRequest(t.Context(), "https://feeds.example/cast.xml", Validators{ETag: "", LastModified: ""},
		httpx.Redact)
	require.NoError(t, err)
	assert.Equal(t, build.UserAgent(), req.UserAgent())
}
