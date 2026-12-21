// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// MusicSetup is a music library that answers from memory and records what it is asked, as the
// library the first run counts, keeps, and scans the music folders with.
type MusicSetup struct {
	// Music are the music folders that the Folders method returns and the KeepFolders method
	// replaces.
	Music []string
	// counted records the folders of each count, in order.
	counted [][]string
	// Found is what every count of the folders finds.
	Found source.FileCount
	// scans counts the calls to Scan.
	scans int
	// mu guards the records, since the calls run outside the update loop.
	mu sync.Mutex
}

// CountFiles records the folders and returns Found.
//
// Parameters:
//   - ctx: fails the count once it ends.
//   - folders: the folders.
//
// Returns:
//   - source.FileCount: Found.
//   - error: the context's error, or nil.
func (m *MusicSetup) CountFiles(ctx context.Context, folders []string) (source.FileCount, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.counted = append(m.counted, slices.Clone(folders))

	if ctx.Err() != nil {
		return source.FileCount{}, fmt.Errorf("count files: %w", ctx.Err())
	}

	return m.Found, nil
}

// Counted returns the folders of each count so far, and how many scans ran.
//
// Returns:
//   - [][]string: the folders of each count, in order.
//   - int: the scans.
func (m *MusicSetup) Counted() ([][]string, int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.counted), m.scans
}

// Folders returns the music folders.
//
// Returns:
//   - []string: Music.
//   - error: nil.
func (m *MusicSetup) Folders(context.Context) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.Music), nil
}

// KeepFolders keeps folders as the music folders.
//
// Parameters:
//   - folders: the folders.
//
// Returns:
//   - error: nil.
func (m *MusicSetup) KeepFolders(_ context.Context, folders []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.Music = slices.Clone(folders)

	return nil
}

// Scan counts the call.
//
// Returns:
//   - source.ScanResult: no changes.
//   - error: nil.
func (m *MusicSetup) Scan(context.Context) (source.ScanResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.scans++

	return source.ScanResult{}, nil
}
