// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Entry is a station read from a playlist, not yet added.
type Entry struct {
	// Name is the playlist's title for the station, or the URL when it has none.
	Name string
	// URL is the stream address.
	URL string
}

// byteOrderMark starts some playlists written on Windows.
const byteOrderMark = "\xef\xbb\xbf"

// ErrNoEntries is returned for a playlist that names no streams.
var ErrNoEntries = errors.New("the playlist holds no stream URLs")

// ReadPlaylist reads stations from an M3U or PLS playlist, telling them apart by the content.
//
// Parameters:
//   - r: the playlist.
//
// Returns:
//   - []Entry: the stations, in playlist order, without duplicate URLs.
//   - error: [ErrNoEntries], or the read failure.
func ReadPlaylist(r io.Reader) ([]Entry, error) {
	var lines []string

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		lines = append(lines, strings.TrimSpace(strings.TrimPrefix(scanner.Text(), byteOrderMark)))
	}

	err := scanner.Err()
	if err != nil {
		return nil, fmt.Errorf("read playlist: %w", err)
	}

	var entries []Entry

	if slices.ContainsFunc(lines, func(line string) bool { return strings.EqualFold(line, "[playlist]") }) {
		entries = readPLS(lines)
	} else {
		entries = readM3U(lines)
	}

	if len(entries) == 0 {
		return nil, ErrNoEntries
	}

	return entries, nil
}

// readM3U reads an M3U playlist, taking names from #EXTINF lines.
//
// Parameters:
//   - lines: the trimmed lines.
//
// Returns:
//   - []Entry: the stations.
func readM3U(lines []string) []Entry {
	var (
		entries []Entry
		title   string
	)

	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "#EXTINF:"):
			_, title, _ = strings.Cut(line, ",")
		case line == "" || strings.HasPrefix(line, "#"):
			// Comments and blank lines carry nothing.
		default:
			entries = appendEntry(entries, strings.TrimSpace(title), line)
			title = ""
		}
	}

	return entries
}

// readPLS reads a PLS playlist, pairing FileN with TitleN.
//
// Parameters:
//   - lines: the trimmed lines.
//
// Returns:
//   - []Entry: the stations, in N order.
func readPLS(lines []string) []Entry {
	files, titles := map[int]string{}, map[int]string{}

	for _, line := range lines {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.ToLower(strings.TrimSpace(key))

		for prefix, into := range map[string]map[int]string{"file": files, "title": titles} {
			number, err := strconv.Atoi(strings.TrimPrefix(key, prefix))
			if strings.HasPrefix(key, prefix) && err == nil {
				into[number] = strings.TrimSpace(value)
			}
		}
	}

	var entries []Entry

	for _, number := range slices.Sorted(maps.Keys(files)) {
		entries = appendEntry(entries, titles[number], files[number])
	}

	return entries
}

// appendEntry adds a stream unless its URL is not a stream URL or is already listed.
//
// Parameters:
//   - entries: the stations so far.
//   - name: the station's title, or "".
//   - rawURL: the stream URL.
//
// Returns:
//   - []Entry: entries with the station added.
func appendEntry(entries []Entry, name, rawURL string) []Entry {
	if CheckURL(rawURL) != nil {
		return entries
	}

	if slices.ContainsFunc(entries, func(e Entry) bool { return e.URL == rawURL }) {
		return entries
	}

	if name == "" {
		name = strings.TrimSuffix(filepath.Base(rawURL), filepath.Ext(rawURL))
	}

	// A URL whose last part is only an extension, such as one that ends in "/.", leaves no name.
	if name == "" {
		name = rawURL
	}

	return append(entries, Entry{Name: cut(name, maxName), URL: rawURL})
}
