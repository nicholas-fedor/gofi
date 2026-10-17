// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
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
	// fileMode keeps a subscription list file readable by the owner only, since a list can hold
	// the private feeds' credentials, and an address of a public feed can still carry something
	// private.
	fileMode = 0o600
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

// ReadOPMLFile reads the feeds of an OPML subscription list file, as [ReadOPML] reads them.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - []Outline: the feeds, in list order.
//   - error: [ErrNoFeeds], or the open, read or parse failure.
func ReadOPMLFile(path string) ([]Outline, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open subscription list: %w", err)
	}

	defer func() { _ = file.Close() }()

	return ReadOPML(file)
}

// WriteOPMLFile writes the podcasts as an OPML subscription list file, as [WriteOPML] writes
// them, replacing the file when it exists. The file is left readable by the owner only, since a
// list with credentials holds them, unless it is not a regular file, such as /dev/stdout.
//
// Parameters:
//   - path: the file.
//   - podcasts: the podcasts, in list order.
//   - now: when the list is written.
//
// Returns:
//   - error: the create, mode, write or close failure.
func WriteOPMLFile(path string, podcasts []Podcast, now time.Time) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, fileMode)
	if err != nil {
		return fmt.Errorf("create subscription list: %w", err)
	}

	err = ownerOnly(file)
	if err == nil {
		err = WriteOPML(file, podcasts, now)
	}

	closeErr := file.Close()
	if closeErr != nil {
		closeErr = fmt.Errorf("close subscription list: %w", closeErr)
	}

	return errors.Join(err, closeErr)
}

// ownerOnly makes a regular file readable and writable by its owner only, and leaves any other
// file, such as a device, as it is.
//
// Parameters:
//   - file: the open file.
//
// Returns:
//   - error: the stat or mode failure.
func ownerOnly(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("check subscription list: %w", err)
	}

	if !info.Mode().IsRegular() {
		return nil
	}

	err = file.Chmod(fileMode)
	if err != nil {
		return fmt.Errorf("restrict subscription list: %w", err)
	}

	return nil
}

// WriteOPML writes the podcasts as an OPML subscription list, which other podcast apps import,
// with each feed's address as the podcast's FeedURL gives it. [Shareable] leaves the private
// feeds out of the podcasts first, and [Revealed] gives them their full addresses instead.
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

// Shareable returns the podcasts a subscription list holds by default: the public ones. A
// private feed's address is either in the secrets store or still carries its credentials, so
// the list leaves it out.
//
// Parameters:
//   - all: the podcasts.
//
// Returns:
//   - []Podcast: the public podcasts, in the order of all.
//   - int: how many private ones were left out.
func Shareable(all []Podcast) ([]Podcast, int) {
	public := make([]Podcast, 0, len(all))

	for i := range all {
		if !all[i].Private && !Private(all[i].FeedURL) {
			public = append(public, all[i])
		}
	}

	return public, len(all) - len(public)
}

// Revealed returns the podcasts with each private feed's full address, from the secrets store,
// for a subscription list the user asks to hold them.
//
// Parameters:
//   - ctx: bounds the store's calls.
//   - creds: the secrets store.
//   - all: the podcasts.
//
// Returns:
//   - []Podcast: the podcasts, in the order of all.
//   - error: the store failure, which names the podcast by title.
func Revealed(ctx context.Context, creds secrets.Store, all []Podcast) ([]Podcast, error) {
	revealed := slices.Clone(all)

	for i := range revealed {
		if !revealed[i].Private {
			continue
		}

		full, err := creds.Get(ctx, FeedItem(revealed[i].ID))
		if err != nil {
			return nil, fmt.Errorf("read the feed's address of %s: %w", revealed[i].Title, err)
		}

		revealed[i].FeedURL = full.Reveal()
	}

	return revealed, nil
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
