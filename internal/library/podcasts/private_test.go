// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
)

// TestPrivate covers telling a private feed by its address. User info or a query string, even an
// empty one, marks it. A plain address, one with only a fragment and one that does not parse do
// not.
func TestPrivate(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		"https://www.patreon.com/rss/show?auth=abc":               true,
		"https://member:pass@feeds.example/show.xml":              true,
		"https://member@feeds.example/show.xml":                   true,
		"https://feeds.example/show.xml?":                         true,
		"  https://feeds.example/show.xml?token=x  ":              true,
		"https://feeds.example/show.xml":                          false,
		"https://feeds.example/show.xml#episodes":                 false,
		"https://api.substack.com/feed/podcast/1/private/abc.rss": false,
		"http://[::1": false,
	}

	for raw, want := range tests {
		assert.Equal(t, want, Private(raw), raw)
	}
}

// TestShown covers the address gofi shows:
//   - without user info, query string and fragment.
//   - the scheme, host and path left as they were.
//   - a placeholder for one that does not parse.
func TestShown(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "https://feeds.example/show.xml", Shown("https://u:p@feeds.example/show.xml?auth=x#frag"))
	assert.Equal(t, "https://feeds.example/show.xml", Shown("https://feeds.example/show.xml?"))
	assert.Equal(t, "https://feeds.example", Shown("https://feeds.example#0123456789abcdef"))
	assert.Equal(t, "(url)", Shown("http://[::1"))
}

// TestKeptAddress covers what a private podcast's row keeps of its address:
//   - the path of one whose credentials are in its user info or query string.
//   - only the scheme and host of one marked private whose token may be in its path.
//   - in both cases, a fragment of 16 hex digits. It is the same for the same address and
//     differs for another one with the same address shown.
func TestKeptAddress(t *testing.T) {
	t.Parallel()

	query := keptAddress("https://www.patreon.com/rss/show?auth=" + testToken)
	assert.Regexp(t, `^https://www\.patreon\.com/rss/show#[0-9a-f]{16}$`, query)
	assert.Equal(t, query, keptAddress("https://www.patreon.com/rss/show?auth="+testToken), "the same address")
	assert.NotEqual(t, query, keptAddress("https://www.patreon.com/rss/show?auth=other"))

	user := keptAddress("https://member:" + testToken + "@feeds.example/show.xml")
	assert.Regexp(t, `^https://feeds\.example/show\.xml#[0-9a-f]{16}$`, user)

	path := keptAddress("https://api.substack.com/feed/podcast/1/private/" + testToken + ".rss")
	assert.Regexp(t, `^https://api\.substack\.com#[0-9a-f]{16}$`, path)

	for _, kept := range []string{query, user, path} {
		assert.NotContains(t, kept, testToken)
	}
}

// TestSealGUID covers the GUID a private feed's episode keeps. One that is no address stays. An
// address becomes a hash of it without its query string, so a token that changes from fetch to
// fetch keeps the GUID. Another path gives another GUID.
func TestSealGUID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "mo-2", sealGUID("mo-2"))
	assert.Equal(t, "urn:uuid:4b7c", sealGUID("urn:uuid:4b7c"))
	assert.Equal(t, "tag:example.com,2026:1", sealGUID("tag:example.com,2026:1"))

	sealed := sealGUID("https://cdn.example/1.mp3?sig=" + testToken)
	assert.Regexp(t, `^sha256:[0-9a-f]{32}$`, sealed)
	assert.Equal(t, sealed, sealGUID("https://cdn.example/1.mp3?sig=rotated"))
	assert.NotEqual(t, sealed, sealGUID("https://cdn.example/2.mp3?sig="+testToken))
	assert.Equal(t, sealed, sealGUID(sealed), "a sealed GUID stays")
}

// TestSafeName covers a name sent to the running gofi. A title and a public address stay. An
// address with credentials becomes the address its private podcast's row keeps, which names the
// same podcast.
func TestSafeName(t *testing.T) {
	t.Parallel()

	db, host := newStore(t), newPrivateHost(t)
	lib := NewLibrary(db, httpx.NewClient())
	useMemory(lib)

	added, err := lib.Add(t.Context(), host.QueryURL())
	require.NoError(t, err)

	assert.Equal(t, "Members Only", SafeName(" Members Only "))
	assert.Equal(t, "https://feeds.example/show.xml", SafeName("https://feeds.example/show.xml"))

	safe := SafeName(host.QueryURL())
	assert.NotContains(t, safe, testToken)

	found, err := Find(t.Context(), db, safe)
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)
}

// TestHideURL covers hiding the address in a failure. A [*url.Error], wrapped or not, shows the
// address given in its place. Another error stays as it is.
func TestHideURL(t *testing.T) {
	t.Parallel()

	failure := errors.New("connection refused")
	urlErr := &url.Error{Op: "Get", URL: "https://api.substack.com/feed/podcast/1/private/" + testToken, Err: failure}

	hidden := HideURL(urlErr, "https://api.substack.com")
	require.ErrorIs(t, hidden, failure)
	assert.Equal(t, `Get "https://api.substack.com": connection refused`, hidden.Error())
	assert.Equal(t, failure, HideURL(failure, "https://api.substack.com"))
	assert.NoError(t, HideURL(nil, "x"))
}

// TestOriginOf covers what a failure shows of a private feed's audio: its scheme and host.
func TestOriginOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "https://cdn.example:8443", OriginOf("https://cdn.example:8443/p/"+testToken+"/1.mp3?a=b"))
	assert.Equal(t, "(url)", OriginOf("http://[::1"))
	assert.Equal(t, "(url)", OriginOf("relative/path"))
}

// TestFeedItem covers the name of a private podcast's item in the secrets store.
func TestFeedItem(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "podcast/3/feed", FeedItem(3))
}

// TestCheckPrivate covers the private addresses gofi keeps: an http or https address up to the
// most one secrets store item holds.
func TestCheckPrivate(t *testing.T) {
	t.Parallel()

	require.NoError(t, checkPrivate("https://feeds.example/show?auth="+testToken))
	require.ErrorIs(t, checkPrivate("feeds.example/show?auth=x"), feed.ErrBadURL)

	long := "https://feeds.example/show?auth=" + strings.Repeat("x", maxSecretURL)
	require.ErrorIs(t, checkPrivate(long), ErrTooLong)
	assert.NotContains(t, checkPrivate(long).Error(), "xxxx", "the error does not repeat the address")
}
