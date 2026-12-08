// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Finder searches radio-browser.info and remembers the station IDs of the last search in a
// file. A short ID that the search showed then identifies its station later, such as in another
// command.
type Finder struct {
	// Client asks radio-browser.info.
	Client *Client
	// Memory is the file that keeps the IDs of the last search, such as gofi's radio search
	// file in its cache directory.
	Memory string
}

// remembered is what the memory file keeps.
type remembered struct {
	// Stations are the station UUIDs of the last search, in its order.
	Stations []string `json:"stations"`
}

// Short IDs and the memory file.
const (
	// shortLength is the length of a short ID, as a search shows it.
	shortLength = 8
	// minShort is the shortest ID taken as the start of a station's UUID.
	minShort = 4
	// memoryDirMode keeps the cache directory to its owner.
	memoryDirMode = 0o700
	// memoryMode keeps the memory file to its owner.
	memoryMode = 0o600
)

var (
	// ErrUnknownID is returned for an ID that matches no station of the last search.
	ErrUnknownID = errors.New(
		"no station of the last search has that id: search again, or give the station's full id",
	)
	// ErrAmbiguousID is returned for a short ID that starts several station IDs of the last
	// search.
	ErrAmbiguousID = errors.New("several stations of the last search start with that id: give more of it")
)

// Remember keeps the IDs of the stations a search found. A short ID then identifies one of them.
//
// Parameters:
//   - found: the stations, in the search's order.
//
// Returns:
//   - error: the write failure.
func (f Finder) Remember(found []Station) error {
	ids := make([]string, 0, len(found))
	for i := range found {
		ids = append(ids, found[i].UUID)
	}

	data, _ := json.Marshal(remembered{Stations: ids})

	err := os.MkdirAll(filepath.Dir(f.Memory), memoryDirMode)
	if err != nil {
		return fmt.Errorf("remember the search: %w", err)
	}

	err = os.WriteFile(f.Memory, data, memoryMode)
	if err != nil {
		return fmt.Errorf("remember the search: %w", err)
	}

	return nil
}

// Search returns the working stations of a query: a top list when the query has no criteria
// and sorts by votes or clicks, or a search otherwise. It does not remember them. The caller
// calls [Finder.Remember] once it has shown them.
//
// Parameters:
//   - ctx: bounds the requests.
//   - query: the query.
//
// Returns:
//   - []Station: the stations.
//   - error: the directory's failure.
func (f Finder) Search(ctx context.Context, query *Query) ([]Station, error) {
	criteria := query.Name + query.Tag + query.Country + query.CountryCode + query.Language + query.Codec
	if criteria != "" {
		return f.Client.Search(ctx, query)
	}

	switch query.Order {
	case OrderVotes:
		return f.Client.topVoted(ctx, query.Limit)
	case OrderClicks:
		return f.Client.topClicked(ctx, query.Limit)
	default:
		return f.Client.Search(ctx, query)
	}
}

// Station returns the station an ID names: a full UUID names itself, and the start of one, such
// as a short ID a search showed, names the station of the last search whose UUID it starts.
//
// Parameters:
//   - ctx: bounds the request.
//   - id: the ID, in any case.
//
// Returns:
//   - Station: the station.
//   - error: [ErrUnknownID], [ErrAmbiguousID], the memory file's read failure, or the
//     directory's failure, such as one for an ID it does not list.
func (f Finder) Station(ctx context.Context, id string) (Station, error) {
	uuid, err := f.resolve(id)
	if err != nil {
		return Station{}, err
	}

	return f.Client.station(ctx, uuid)
}

// recall returns the IDs the last search found.
//
// Returns:
//   - []string: the station UUIDs, in the search's order, or nil when no search is remembered.
//   - error: the read failure.
func (f Finder) recall() ([]string, error) {
	data, err := os.ReadFile(f.Memory)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the last search: %w", err)
	default:
	}

	var memory remembered

	_ = json.Unmarshal(data, &memory) //nolint:errcheck // A file that does not decode names no station.

	return memory.Stations, nil
}

// resolve returns the UUID an ID names: a full UUID names itself, and the start of one, such as
// a short ID a search showed, names the station of the last search whose UUID it starts.
//
// Parameters:
//   - id: the ID, in any case.
//
// Returns:
//   - string: the station's UUID in lower case.
//   - error: [ErrUnknownID], [ErrAmbiguousID], or the read failure.
func (f Finder) resolve(id string) (string, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if ValidID(id) {
		return id, nil
	}

	if len(id) < minShort {
		return "", fmt.Errorf("%w: %q", ErrUnknownID, id)
	}

	known, err := f.recall()
	if err != nil {
		return "", err
	}

	var matches []string

	for _, station := range known {
		if strings.HasPrefix(station, id) && ValidID(station) {
			matches = append(matches, station)
		}
	}

	switch len(matches) {
	case 0:
		return "", fmt.Errorf("%w: %q", ErrUnknownID, id)
	case 1:
		return matches[0], nil
	default:
		return "", fmt.Errorf("%w: %q", ErrAmbiguousID, id)
	}
}

// ShortIDs returns the IDs a search shows: the first eight characters of each station's UUID,
// or more of them while two stations of the search share their start.
//
// Parameters:
//   - found: the stations.
//
// Returns:
//   - []string: the short IDs, in the stations' order.
func ShortIDs(found []Station) []string {
	for length := shortLength; ; length++ {
		ids := make([]string, 0, len(found))
		seen := make(map[string]bool, len(found))
		longest := 0

		for i := range found {
			id := found[i].UUID[:min(length, len(found[i].UUID))]
			if seen[id] {
				longest = max(longest, len(found[i].UUID))
			}

			seen[id] = true
			ids = append(ids, id)
		}

		if longest == 0 || length >= longest {
			return ids
		}
	}
}
