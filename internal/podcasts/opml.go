// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Outline is a feed of an OPML subscription list.
type Outline struct {
	// Title is what the list calls the feed, or "".
	Title string
	// URL is the feed's address.
	URL string
}

// opmlDocument is an OPML document, as gofi reads and writes it.
//
//nolint:tagliatelle // The element and attribute names are OPML's.
type opmlDocument struct {
	// XMLName names the root element.
	XMLName xml.Name `xml:"opml"`
	// Version is the OPML version.
	Version string `xml:"version,attr"`
	// Head holds the list's title and date.
	Head opmlHead `xml:"head"`
	// Body holds the outlines.
	Body opmlBody `xml:"body"`
}

// opmlHead is the head of an OPML document.
//
//nolint:tagliatelle // The element names are OPML's.
type opmlHead struct {
	// Title is the list's title.
	Title string `xml:"title,omitempty"`
	// Created is when the list was written, in RFC 1123 form.
	Created string `xml:"dateCreated,omitempty"`
}

// opmlBody is the body of an OPML document.
//
//nolint:tagliatelle // The element names are OPML's.
type opmlBody struct {
	// Outlines are the top-level outlines.
	Outlines []opmlOutline `xml:"outline"`
}

// opmlOutline is one outline: a feed, or a folder of outlines.
//
//nolint:tagliatelle // The attribute names are OPML's.
type opmlOutline struct {
	// Type is rss for a feed.
	Type string `xml:"type,attr,omitempty"`
	// Text is the outline's text, which apps show.
	Text string `xml:"text,attr"`
	// Title is the outline's title.
	Title string `xml:"title,attr,omitempty"`
	// XMLURL is the feed's address.
	XMLURL string `xml:"xmlUrl,attr,omitempty"`
	// Outlines are the outlines inside a folder.
	Outlines []opmlOutline `xml:"outline"`
}

// Subscription lists.
const (
	// maxOPML is the most bytes of a subscription list read.
	maxOPML = 8 << 20
	// maxDepth is the deepest folder whose feeds are read.
	maxDepth = 8
	// opmlVersion is the OPML version gofi writes.
	opmlVersion = "2.0"
	// opmlTitle titles the lists gofi writes.
	opmlTitle = "gofi podcasts"
	// feedType is the outline type of a feed.
	feedType = "rss"
)

// ErrNoFeeds is returned for a subscription list that names no feed gofi fetches.
var ErrNoFeeds = errors.New("the list names no podcast feeds")

// ReadOPML reads the feeds of an OPML subscription list, such as another podcast app exports,
// from every folder of it. Each feed is named once, and an address that is not http or https
// is left out.
//
// Parameters:
//   - r: the list.
//
// Returns:
//   - []Outline: the feeds, in list order.
//   - error: [ErrNoFeeds], or the read or parse failure.
func ReadOPML(r io.Reader) ([]Outline, error) {
	var doc opmlDocument

	decoder := xml.NewDecoder(io.LimitReader(r, maxOPML))

	decoder.Strict = false

	err := decoder.Decode(&doc)
	if err != nil {
		return nil, fmt.Errorf("read subscription list: %w", err)
	}

	var feeds []Outline

	seen := map[string]bool{}

	collect(doc.Body.Outlines, 0, func(outline *opmlOutline) {
		address := cleanURL(outline.XMLURL)
		if address == "" || seen[address] {
			return
		}

		seen[address] = true

		title := cleanText(outline.Title, maxTitle)
		if title == "" {
			title = cleanText(outline.Text, maxTitle)
		}

		feeds = append(feeds, Outline{Title: title, URL: address})
	})

	if len(feeds) == 0 {
		return nil, ErrNoFeeds
	}

	return feeds, nil
}

// WriteOPML writes the podcasts as an OPML subscription list, which other podcast apps import.
// It holds each feed's full address, since the list exists to be imported elsewhere.
//
// Parameters:
//   - out: where the list goes.
//   - podcasts: the podcasts, in list order.
//   - now: when the list is written.
//
// Returns:
//   - error: the write failure.
func WriteOPML(out io.Writer, podcasts []Podcast, now time.Time) error {
	doc := opmlDocument{
		XMLName: xml.Name{Space: "", Local: "opml"}, Version: opmlVersion,
		Head: opmlHead{Title: opmlTitle, Created: now.UTC().Format(time.RFC1123)},
		Body: opmlBody{Outlines: make([]opmlOutline, 0, len(podcasts))},
	}

	for _, podcast := range podcasts {
		doc.Body.Outlines = append(doc.Body.Outlines, opmlOutline{
			Type: feedType, Text: podcast.Title, Title: podcast.Title, XMLURL: podcast.FeedURL, Outlines: nil,
		})
	}

	_, err := io.WriteString(out, xml.Header)
	if err != nil {
		return fmt.Errorf("write subscription list: %w", err)
	}

	encoder := xml.NewEncoder(out)
	encoder.Indent("", "  ")

	err = encoder.Encode(doc)
	if err != nil {
		return fmt.Errorf("write subscription list: %w", err)
	}

	_, err = io.WriteString(out, "\n")
	if err != nil {
		return fmt.Errorf("write subscription list: %w", err)
	}

	return nil
}

// collect hands each outline with a feed address to found, folders first to last, down to
// [maxDepth] levels.
//
// Parameters:
//   - outlines: the outlines of one level.
//   - depth: the level, 0 at the top.
//   - found: receives each outline that names a feed.
func collect(outlines []opmlOutline, depth int, found func(outline *opmlOutline)) {
	if depth >= maxDepth {
		return
	}

	for i := range outlines {
		outline := &outlines[i]

		if strings.TrimSpace(outline.XMLURL) != "" {
			found(outline)
		}

		collect(outline.Outlines, depth+1, found)
	}
}
