// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package feed

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/mmcdole/gofeed"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/refusal"
)

// Validators are what a server sent with a feed. A later fetch sends them back, and the server
// returns the feed only when it changed. Each is "" when the server sent none.
type Validators struct {
	// ETag is the feed's entity tag.
	ETag string
	// LastModified is when the server says the feed last changed.
	LastModified string
}

// Feed is what a podcast's feed says, the cleaned podcast and its episodes.
type Feed struct {
	// Title is the podcast's title, or "".
	Title string
	// Author is who makes it, or "".
	Author string
	// Image is the address of its cover art, or "".
	Image string
	// Items are the episodes with audio, in feed order.
	Items []Item
}

// Fetched is the answer to a fetch of a feed.
type Fetched struct {
	// Feed is what the feed says, or nil when it did not change since the validators sent.
	Feed *Feed
	// Validators are what the server sent with the feed this time.
	Validators Validators
}

// Fetching feeds.
const (
	// feedTimeout bounds fetching one feed, long enough for a long-running show's feed of many
	// megabytes.
	feedTimeout = time.Minute
	// maxFeed is the most bytes of a feed read.
	maxFeed = 32 << 20
	// cdataStart opens a CDATA section.
	cdataStart = "<![CDATA["
	// cdataEnd closes a CDATA section.
	cdataEnd = "]]>"
	// maxTags is the most tags a feed may have.
	//
	// The parser keeps maps for every element it does not know, so a feed of tiny empty elements
	// would take far more memory than its bytes. A feed of thousands of episodes has a few hundred
	// thousand tags.
	maxTags = 512 << 10
	// maxItems is the most episodes a feed may have. The parser builds a whole item for each, which
	// costs many times its tags. A feed of tiny empty items would take hundreds of megabytes even
	// within the tag limit.
	maxItems = 25_000
	// acceptFeeds is the Accept header of a feed request.
	acceptFeeds = "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.9, */*;q=0.5"
)

// itemNameEnds are the bytes that can follow an element's name in its start tag.
var itemNameEnds = []byte(">/ \t\r\n")

// Errors about a feed. Each is the caller's mistake, since gofi cannot fetch a podcast feed from
// the address.
var (
	// ErrNotFeed is returned for an address that does not answer with a podcast feed.
	ErrNotFeed = refusal.New("the address is not a podcast feed")
	// ErrFeedRefused is returned when the server refuses the feed.
	ErrFeedRefused = refusal.New("the server refused the feed")
	// ErrBadURL is returned for a feed address that is not http or https.
	ErrBadURL = refusal.New("feed URL must start with http:// or https://")
)

// CheckURL reports whether rawURL can be a feed's address.
//
// Parameters:
//   - rawURL: the address.
//
// Returns:
//   - error: [ErrBadURL], or nil.
func CheckURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ErrBadURL
	}

	return nil
}

// Fetch fetches a feed and parses it. It asks for the feed only when it changed since known, or
// always without validators.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - client: sends the request.
//   - rawURL: the feed's address.
//   - known: the validators of the last fetch, empty for a first fetch.
//   - redact: hides the address in a failure, such as the redaction of package httpx.
//
// Returns:
//   - Fetched: the feed, or no feed when the server says it did not change.
//   - error: [ErrFeedRefused], [ErrNotFeed], or the redacted request failure.
func Fetch(
	ctx context.Context, client *http.Client, rawURL string, known Validators, redact func(err error) error,
) (Fetched, error) {
	// A feed on the public internet may not redirect gofi onto the user's own network.
	ctx, cancel := context.WithTimeout(httpx.WithOrigin(ctx, rawURL), feedTimeout)
	defer cancel()

	req, err := feedRequest(ctx, rawURL, known, redact)
	if err != nil {
		return Fetched{}, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return Fetched{}, fmt.Errorf("fetch feed: %w", redact(err))
	}

	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusNotModified && known != (Validators{ETag: "", LastModified: ""}):
		return Fetched{Feed: nil, Validators: known}, nil
	case resp.StatusCode == http.StatusOK:
	default:
		return Fetched{}, fmt.Errorf("%w: %w", ErrFeedRefused, cause.Status(resp.StatusCode))
	}

	body, err := readFeed(resp.Body, redact)
	if err != nil {
		return Fetched{}, err
	}

	parsed, err := parse(bytes.NewReader(body))
	if err != nil {
		return Fetched{}, err
	}

	validators := Validators{
		ETag:         cleanText(resp.Header.Get("ETag"), maxTitle),
		LastModified: cleanText(resp.Header.Get("Last-Modified"), maxTitle),
	}

	return Fetched{Feed: parsed, Validators: validators}, nil
}

// feedRequest builds the request for a feed, which asks for it only when it changed since the
// validators of the last fetch.
//
// Parameters:
//   - ctx: bounds the request.
//   - rawURL: the feed's address.
//   - known: the validators of the last fetch, empty for a first fetch.
//   - redact: hides the address in a failure.
//
// Returns:
//   - *[http.Request]: the request.
//   - error: the redacted failure to build it.
func feedRequest(
	ctx context.Context, rawURL string, known Validators, redact func(err error) error,
) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("fetch feed: %w", redact(err))
	}

	req.Header.Set("User-Agent", build.UserAgent())
	req.Header.Set("Accept", acceptFeeds)

	if known.ETag != "" {
		req.Header.Set("If-None-Match", known.ETag)
	}

	if known.LastModified != "" {
		req.Header.Set("If-Modified-Since", known.LastModified)
	}

	return req, nil
}

// readFeed reads a feed's body. It refuses a feed over 32 MiB, over 524,288 tags, or over 25,000
// episodes.
//
// Parameters:
//   - body: the response body.
//   - redact: keeps credentials out of a read error.
//
// Returns:
//   - []byte: the feed.
//   - error: [ErrNotFeed] for a feed too large, or the read failure.
func readFeed(body io.Reader, redact func(error) error) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, maxFeed+1))
	if err != nil {
		return nil, fmt.Errorf("read feed: %w", redact(err))
	}

	if len(data) > maxFeed {
		return nil, fmt.Errorf("%w: the feed is over %d bytes", ErrNotFeed, maxFeed)
	}

	tags, items := countTags(data)

	switch {
	case tags > maxTags:
		return nil, fmt.Errorf("%w: the feed holds over %d tags", ErrNotFeed, maxTags)
	case items > maxItems:
		return nil, fmt.Errorf("%w: the feed holds over %d episodes", ErrNotFeed, maxItems)
	default:
	}

	return data, nil
}

// countTags counts the tags of an XML document without parsing it.
//
// That is every "<" outside a CDATA section, since text escapes its own. The show notes many feeds
// hold in CDATA sections cost the parser nothing, so their tags are not counted. It counts the RSS
// items and Atom entries among them too.
//
// Parameters:
//   - body: the document.
//
// Returns:
//   - tags: the tags.
//   - items: the item and entry start tags.
//
//nolint:nonamedreturns // Same-type returns need names.
func countTags(body []byte) (tags, items int) {
	for {
		at := bytes.IndexByte(body, '<')
		if at < 0 {
			return tags, items
		}

		body = body[at:]

		if bytes.HasPrefix(body, []byte(cdataStart)) {
			end := bytes.Index(body, []byte(cdataEnd))
			if end < 0 {
				return tags, items
			}

			body = body[end+len(cdataEnd):]

			continue
		}

		tags++

		if startsItem(body) {
			items++
		}

		body = body[1:]
	}
}

// startsItem reports whether a tag is the start tag of an RSS item or an Atom entry.
//
// Parameters:
//   - tag: the document from the tag's "<".
//
// Returns:
//   - bool: whether the tag opens an item or an entry.
func startsItem(tag []byte) bool {
	for _, name := range []string{"<item", "<entry"} {
		rest, ok := bytes.CutPrefix(tag, []byte(name))
		if ok && (len(rest) == 0 || bytes.IndexByte(itemNameEnds, rest[0]) >= 0) {
			return true
		}
	}

	return false
}

// parse parses an RSS or Atom feed with its iTunes tags and keeps the items that have audio.
//
// Parameters:
//   - body: the feed.
//
// Returns:
//   - *Feed: what the feed says, cleaned.
//   - error: [ErrNotFeed] for a document that is not a feed.
func parse(body io.Reader) (*Feed, error) {
	parser := gofeed.NewParser()

	// The first picture of an episode's show notes is often an advertisement or a tracking pixel, so
	// it is never taken as the episode's image.
	parser.RSSTranslator = &gofeed.DefaultRSSTranslator{DisableContentImageScan: true}

	raw, err := parser.Parse(body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotFeed, err)
	}

	parsed := &Feed{
		Title: cleanText(raw.Title, maxTitle), Author: feedAuthor(raw), Image: feedImage(raw), Items: nil,
	}

	for _, entry := range raw.Items {
		item, ok := itemOf(entry)
		if ok {
			parsed.Items = append(parsed.Items, item)
		}
	}

	return parsed, nil
}

// feedAuthor returns who makes a podcast, by its iTunes author or else the feed's first author.
//
// Parameters:
//   - raw: the parsed feed.
//
// Returns:
//   - string: the author, cleaned, or "".
func feedAuthor(raw *gofeed.Feed) string {
	if raw.ITunesExt != nil && raw.ITunesExt.Author != "" {
		return cleanText(raw.ITunesExt.Author, maxTitle)
	}

	for _, person := range raw.Authors {
		if person != nil && person.Name != "" {
			return cleanText(person.Name, maxTitle)
		}
	}

	return ""
}

// feedImage returns the address of a podcast's cover art, which is its iTunes image or else the
// feed's image.
//
// Parameters:
//   - raw: the parsed feed.
//
// Returns:
//   - string: the address, or "" when the feed gives none gofi fetches.
func feedImage(raw *gofeed.Feed) string {
	itunes := ""
	if raw.ITunesExt != nil {
		itunes = raw.ITunesExt.Image
	}

	return firstImage(itunes, raw.Image)
}

// firstImage returns the first address gofi fetches of an iTunes image and the image of the feed
// format's own tags.
//
// Parameters:
//   - itunes: the address of the iTunes image, or "".
//   - other: the other image, or nil.
//
// Returns:
//   - string: the address, or "" when gofi fetches neither.
func firstImage(itunes string, other *gofeed.Image) string {
	if image := cleanURL(itunes); image != "" {
		return image
	}

	if other != nil {
		return cleanURL(other.URL)
	}

	return ""
}
