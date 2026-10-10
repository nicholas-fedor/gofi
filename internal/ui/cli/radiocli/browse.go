// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"

	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
)

// The lists radio-browser.info keeps, as gofi radio browse names them.
const (
	// ListTags lists the tags.
	ListTags = "tags"
	// ListCountries lists the countries.
	ListCountries = "countries"
	// ListLanguages lists the languages.
	ListLanguages = "languages"
)

// ErrBadList is returned for a list radio-browser.info does not keep.
var ErrBadList = errors.New("lists are tags, countries or languages")

// Browse writes one of radio-browser.info's lists with how many working stations each entry has,
// most first: the tags, the countries with their codes, or the languages.
//
// Parameters:
//   - ctx: bounds the requests.
//   - out: where the list goes.
//   - list: tags, countries or languages.
//   - limit: the most entries shown, or 0 for every one.
//
// Returns:
//   - error: [ErrBadList], [ErrBadLimit], the directory's failure, or the write failure.
func (f Finder) Browse(ctx context.Context, out io.Writer, list string, limit int) error {
	if limit < 0 || limit > maxLimit {
		return fmt.Errorf("%w: %d", ErrBadLimit, limit)
	}

	var (
		entries []browser.Count
		header  string
		err     error
	)

	row := func(entry *browser.Count) string { return entry.Name + "\t" + strconv.Itoa(entry.Stations) }

	switch list {
	case ListTags:
		header = "TAG\tSTATIONS"
		entries, err = f.Directory.Tags(ctx)
	case ListCountries:
		header = "CODE\tCOUNTRY\tSTATIONS"
		entries, err = f.Directory.Countries(ctx)
		row = func(entry *browser.Count) string {
			return entry.Code + "\t" + entry.Name + "\t" + strconv.Itoa(entry.Stations)
		}
	case ListLanguages:
		header = "LANGUAGE\tSTATIONS"
		entries, err = f.Directory.Languages(ctx)
	default:
		return fmt.Errorf("%w: %q", ErrBadList, list)
	}

	if err != nil {
		return err //nolint:wrapcheck // The directory's errors say what failed.
	}

	if limit > 0 {
		entries = entries[:min(limit, len(entries))]
	}

	return writeCounts(out, header, entries, row)
}

// writeCounts writes a list under its header.
//
// Parameters:
//   - out: where the list goes.
//   - header: the header, its columns split by tabs.
//   - entries: the entries.
//   - row: the line of an entry, its columns split by tabs.
//
// Returns:
//   - error: the write failure.
func writeCounts(out io.Writer, header string, entries []browser.Count, row func(entry *browser.Count) string) error {
	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	_, err := fmt.Fprintln(table, header)
	if err != nil {
		return fmt.Errorf("write list: %w", err)
	}

	for i := range entries {
		_, err = fmt.Fprintln(table, row(&entries[i]))
		if err != nil {
			return fmt.Errorf("write list: %w", err)
		}
	}

	err = table.Flush()
	if err != nil {
		return fmt.Errorf("write list: %w", err)
	}

	return nil
}
