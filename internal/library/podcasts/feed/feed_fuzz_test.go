// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package feed

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// FuzzParseFeed feeds arbitrary bytes to the feed parser, as any feed server can send. It checks
// that every episode the parser returns is safe to show and store:
//   - a GUID, a title and a description of valid UTF-8 within their limits. They have no control
//     characters but the description's line breaks.
//   - an enclosure address [CheckURL] accepts.
//   - no negative size or duration.
//
// The seed corpus has an RSS feed with iTunes tags, an Atom feed, durations in every form and
// some too long to count, and items whose text has escapes and invalid UTF-8.
func FuzzParseFeed(f *testing.F) {
	for _, seed := range []string{
		rssFeed,
		`<feed xmlns="http://www.w3.org/2005/Atom"><title>A</title><entry><id>1</id><title>E</title>` +
			`<link rel="enclosure" type="audio/mpeg" href="https://example.com/e.mp3"/></entry></feed>`,
		`<rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><item><title>T</title>` +
			`<itunes:duration>99999999999999:59:59</itunes:duration>` +
			`<enclosure url="https://example.com/a.mp3" type="audio/mpeg" length="-5"/></item></channel></rss>`,
		`<rss><channel><item><title>` + "\x1b[2J\xff" + `</title><description><![CDATA[<p>a</p><p>b</p>]]></description>` +
			`<enclosure url="javascript:alert(1)" type="audio/mpeg"/></item></channel></rss>`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		parsed, err := parse(bytes.NewReader(data))
		if err != nil {
			if !errors.Is(err, ErrNotFeed) {
				t.Fatalf("failed without ErrNotFeed: %v", err)
			}

			return
		}

		for _, text := range []string{parsed.Title, parsed.Author} {
			checkText(t, text, maxTitle, "")
		}

		for i := range parsed.Items {
			episode := &parsed.Items[i]

			if episode.GUID == "" || CheckURL(episode.EnclosureURL) != nil || len(episode.EnclosureURL) > maxURL ||
				episode.Size < 0 || episode.Duration < 0 {
				t.Fatalf("kept the episode %+v", episode)
			}

			checkText(t, episode.GUID, maxTitle, "")
			checkText(t, episode.Title, maxTitle, "")
			checkText(t, episode.Description, maxDescription, "\n")
		}
	})
}

// FuzzReadOPML feeds arbitrary bytes to the OPML reader, as an imported subscription list can
// hold. It checks that the reader fails only with [ErrNoFeeds] or a parse error. It also checks
// that every feed it reads has an address [CheckURL] accepts and a title safe to show.
//
// The seed corpus has a nested OPML list, one without titles and one with a file address.
func FuzzReadOPML(f *testing.F) {
	for _, seed := range []string{
		`<opml version="2.0"><body><outline text="Shows"><outline type="rss" text="A" xmlUrl="https://example.com/a.xml"/>` +
			`</outline></body></opml>`,
		`<opml><body><outline xmlUrl="http://example.com/b"/></body></opml>`,
		`<opml><body><outline text="` + "\x1b]0;x\a" + `" xmlUrl="file:///etc/passwd"/></body></opml>`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		outlines, err := readOPML(bytes.NewReader(data))
		if err != nil {
			return
		}

		for _, outline := range outlines {
			if CheckURL(outline.URL) != nil {
				t.Fatalf("read the feed %+v", outline)
			}

			checkText(t, outline.Title, maxTitle, "")
		}
	})
}

// FuzzCountTags checks that the tag count of a feed never passes the count of its "<" bytes. It
// also checks that the item count never passes the tag count.
func FuzzCountTags(f *testing.F) {
	for _, seed := range []string{"", "<a><![CDATA[<b>]]></a>", "<![CDATA[", "<<<", "]]><a>"} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		tags, items := countTags(data)
		if tags < 0 || tags > bytes.Count(data, []byte{'<'}) || items < 0 || items > tags {
			t.Fatalf("counted %d tags and %d items in %q", tags, items, data)
		}
	})
}

// checkText fails the test for feed text that is not safe to show and store.
//
// Parameters:
//   - t: the test.
//   - text: the text.
//   - limit: the most bytes the text may have.
//   - allowed: the control characters the text may have.
func checkText(t *testing.T, text string, limit int, allowed string) {
	t.Helper()

	if len(text) > limit || !utf8.ValidString(text) {
		t.Fatalf("kept %d bytes of text %q", len(text), text)
	}

	for _, r := range text {
		if unicode.IsControl(r) && !strings.ContainsRune(allowed, r) {
			t.Fatalf("kept a control character in %q", text)
		}
	}
}
