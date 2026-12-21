// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package private

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
)

// testToken is the private feeds' token. Nothing but the secrets store may hold it.
const testToken = "tok-7f3a91c2e5"

// TestPrivate covers telling a private feed by its address. User info and a query string mark it,
// even an empty query string. A plain address, one with only a fragment, and one that does not
// parse do not.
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
		assert.Equal(t, want, Is(raw), raw)
	}
}

// TestShown covers the address gofi shows:
//   - without user info, query string, and fragment.
//   - the scheme, host, and path left as they were.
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

	query := Kept("https://www.patreon.com/rss/show?auth=" + testToken)
	assert.Regexp(t, `^https://www\.patreon\.com/rss/show#[0-9a-f]{16}$`, query)
	assert.Equal(t, query, Kept("https://www.patreon.com/rss/show?auth="+testToken), "the same address")
	assert.NotEqual(t, query, Kept("https://www.patreon.com/rss/show?auth=other"))

	user := Kept("https://member:" + testToken + "@feeds.example/show.xml")
	assert.Regexp(t, `^https://feeds\.example/show\.xml#[0-9a-f]{16}$`, user)

	path := Kept("https://api.substack.com/feed/podcast/1/private/" + testToken + ".rss")
	assert.Regexp(t, `^https://api\.substack\.com#[0-9a-f]{16}$`, path)

	for _, kept := range []string{query, user, path} {
		assert.NotContains(t, kept, testToken)
	}
}

// TestSealGUID covers the GUID a private feed's episode keeps. One that is no address stays, and an
// address becomes a hash of it without its query string, so a token that changes from fetch to
// fetch keeps the GUID while another path gives another.
func TestSealGUID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "mo-2", SealGUID("mo-2"))
	assert.Equal(t, "urn:uuid:4b7c", SealGUID("urn:uuid:4b7c"))
	assert.Equal(t, "tag:example.com,2026:1", SealGUID("tag:example.com,2026:1"))

	sealed := SealGUID("https://cdn.example/1.mp3?sig=" + testToken)
	assert.Regexp(t, `^sha256:[0-9a-f]{32}$`, sealed)
	assert.Equal(t, sealed, SealGUID("https://cdn.example/1.mp3?sig=rotated"))
	assert.NotEqual(t, sealed, SealGUID("https://cdn.example/2.mp3?sig="+testToken))
	assert.Equal(t, sealed, SealGUID(sealed), "a sealed GUID stays")
}

// TestSafeName covers a name sent to the running gofi. A title and a public address stay, and an
// address with credentials becomes the address its private podcast's row keeps, which identifies
// the same podcast.
func TestSafeName(t *testing.T) {
	t.Parallel()

	address := "https://feeds.example/feed.xml?token=" + testToken

	assert.Equal(t, "Members Only", SafeName(" Members Only "))
	assert.Equal(t, "https://feeds.example/show.xml", SafeName("https://feeds.example/show.xml"))

	safe := SafeName(address)
	assert.NotContains(t, safe, testToken)
	assert.Equal(t, Kept(address), safe, "the address the podcast's row keeps")
}

// TestHideURL covers hiding the address in a failure. A [*url.Error], wrapped or not, shows the
// address given in its place, and another error stays as it is.
func TestHideURL(t *testing.T) {
	t.Parallel()

	failure := errors.New("connection refused")
	urlErr := &url.Error{Op: "Get", URL: "https://api.substack.com/feed/podcast/1/private/" + testToken, Err: failure}

	hidden := Hide(urlErr, "https://api.substack.com")
	require.ErrorIs(t, hidden, failure)
	assert.Equal(t, `Get "https://api.substack.com": connection refused`, hidden.Error())
	assert.Equal(t, failure, Hide(failure, "https://api.substack.com"))
	assert.NoError(t, Hide(nil, "x"))
}

// TestOriginOf covers what a failure shows of a private feed's audio, which is its scheme and host.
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

// TestCheckPrivate covers the private addresses gofi keeps, which are http or https and at most the
// largest value one item of a secrets store accepts.
func TestCheckPrivate(t *testing.T) {
	t.Parallel()

	require.NoError(t, Check("https://feeds.example/show?auth="+testToken))
	require.ErrorIs(t, Check("feeds.example/show?auth=x"), feed.ErrBadURL)

	long := "https://feeds.example/show?auth=" + strings.Repeat("x", maxSecretURL)
	require.ErrorIs(t, Check(long), ErrTooLong)
	assert.NotContains(t, Check(long).Error(), "xxxx", "the error does not repeat the address")
}
