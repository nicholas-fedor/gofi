// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package feed

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/refusal"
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
	// Type is "rss" for a feed.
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
	// opmlVersion is the version of OPML that gofi writes.
	opmlVersion = "2.0"
	// opmlTitle titles the lists gofi writes.
	opmlTitle = "gofi podcasts"
	// feedType is the outline type of a feed.
	feedType = "rss"
	// fileMode lets only the owner read a subscription list file. A list can include the private
	// feeds' credentials. An address of a public feed can still have something private in it.
	fileMode = 0o600
)

// ErrNoFeeds is returned for a subscription list without a feed that gofi fetches, the caller's
// mistake.
var ErrNoFeeds = refusal.New("the list names no podcast feeds")

// readOPML reads the feeds of an OPML subscription list from every folder of it. Another podcast
// app can export such a list. Each feed is named once. An address that is not http or https is
// left out.
//
// Parameters:
//   - r: the list.
//
// Returns:
//   - []Outline: the feeds, in list order.
//   - error: [ErrNoFeeds], or the read or parse failure.
func readOPML(r io.Reader) ([]Outline, error) {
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

// ReadOPMLFile reads the feeds of an OPML subscription list file from every folder of it.
//
// Another podcast app can export such a list. Each feed is named once. An address that is not
// http or https is left out.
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

	return readOPML(file)
}

// WriteOPMLFile writes the feeds as an OPML subscription list file, as [WriteOPML] writes them.
// It replaces the file when it exists. The file is left readable by the owner only, since a list
// with credentials holds them. A file that is not a regular file, such as /dev/stdout, keeps its
// mode.
//
// Parameters:
//   - path: the file.
//   - feeds: the feeds, in list order.
//   - now: when the list is written.
//
// Returns:
//   - error: the create, mode, write or close failure.
func WriteOPMLFile(path string, feeds []Outline, now time.Time) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, fileMode)
	if err != nil {
		return fmt.Errorf("create subscription list: %w", err)
	}

	err = ownerOnly(file)
	if err == nil {
		err = WriteOPML(file, feeds, now)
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

// WriteOPML writes the feeds as an OPML subscription list, which other podcast apps import. Each
// feed's address is as its URL gives it.
//
// Parameters:
//   - out: where the list goes.
//   - feeds: the feeds, in list order.
//   - now: when the list is written.
//
// Returns:
//   - error: the write failure.
func WriteOPML(out io.Writer, feeds []Outline, now time.Time) error {
	doc := opmlDocument{
		XMLName: xml.Name{Space: "", Local: "opml"}, Version: opmlVersion,
		Head: opmlHead{Title: opmlTitle, Created: now.UTC().Format(time.RFC1123)},
		Body: opmlBody{Outlines: make([]opmlOutline, 0, len(feeds))},
	}

	for _, listed := range feeds {
		doc.Body.Outlines = append(doc.Body.Outlines, opmlOutline{
			Type: feedType, Text: listed.Title, Title: listed.Title, XMLURL: listed.URL, Outlines: nil,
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

// collect hands each outline with a feed address to found, folders first to last. It reads
// folders down to 8 levels deep.
//
// Parameters:
//   - outlines: the outlines of one level.
//   - depth: the level, 0 at the top.
//   - found: receives each outline that has a feed address.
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
