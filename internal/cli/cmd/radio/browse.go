// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// The lists radio-browser.info keeps, as gofi radio browse names them.
const (
	// listTags lists the tags.
	listTags = "tags"
	// listCountries lists the countries.
	listCountries = "countries"
	// listLanguages lists the languages.
	listLanguages = "languages"
)

// errBadList is returned for a list radio-browser.info does not keep.
var errBadList = errors.New("lists are tags, countries, or languages")

// browseList writes one of radio-browser.info's lists with how many working stations each entry
// has, most first: the tags, the countries with their codes, or the languages.
//
// Parameters:
//   - ctx: bounds the requests.
//   - out: where the list goes.
//   - client: radio-browser.info.
//   - list: tags, countries or languages.
//   - limit: the most entries shown, or 0 for every one.
//
// Returns:
//   - error: a refusal of a list radio-browser.info does not keep or of a limit out of range,
//     the directory's failure, or the write failure.
func browseList(ctx context.Context, out io.Writer, client *directory.Client, list string, limit int) error {
	if limit < 0 || limit > maxLimit {
		return fmt.Errorf("%w: %d", errBadLimit, limit)
	}

	var (
		entries []directory.Count
		header  []string
		err     error
	)

	row := func(entry *directory.Count) []string { return []string{entry.Name, strconv.Itoa(entry.Stations)} }

	switch list {
	case listTags:
		header = []string{"TAG", "STATIONS"}
		entries, err = client.Tags(ctx)
	case listCountries:
		header = []string{"CODE", "COUNTRY", "STATIONS"}
		entries, err = client.Countries(ctx)
		row = func(entry *directory.Count) []string {
			return []string{entry.Code, entry.Name, strconv.Itoa(entry.Stations)}
		}
	case listLanguages:
		header = []string{"LANGUAGE", "STATIONS"}
		entries, err = client.Languages(ctx)
	default:
		return fmt.Errorf("%w: %q", errBadList, list)
	}

	if err != nil {
		return err //nolint:wrapcheck // The directory's errors say what failed.
	}

	if limit > 0 {
		entries = entries[:min(limit, len(entries))]
	}

	table := output.NewTable(out)
	table.Row(header...)

	for i := range entries {
		table.Row(row(&entries[i])...)
	}

	return table.Flush()
}
