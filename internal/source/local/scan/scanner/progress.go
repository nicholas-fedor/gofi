// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// ScanCounted indexes roots as [Scanner.Scan] does. It hands progress each audio file the scan's
// walks come to, changed or not. Each call tells how many files they have come to so far and how
// many there are. How many there are is how many tracks the index holds under roots, which saves
// walking every folder twice on a rescan. When the index holds none, it is how many audio files
// [Scanner.Count] finds. The scan calls the progress function once per file on the goroutine that
// called ScanCounted. The function must return without delay, because the scan waits for it.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - roots: the folders.
//   - progress: receives how many audio files the scan has come to, and how many there are.
//
// Returns:
//   - source.ScanResult: what the scan found.
//   - error: the cancellation of ctx, or the count or scan failure.
func (s *Scanner) ScanCounted(
	ctx context.Context, roots []string, progress func(found, total int),
) (source.ScanResult, error) {
	total, err := s.indexed(ctx, roots)
	if err != nil {
		return source.ScanResult{}, err
	}

	if total == 0 {
		counted, countErr := s.Count(ctx, roots)
		if countErr != nil {
			return source.ScanResult{}, countErr
		}

		total = counted.Files
	}

	s.progress = func(found int) { progress(found, total) }

	defer func() { s.progress = nil }()

	return s.Scan(ctx, roots)
}

// indexed returns how many tracks the index holds under roots.
//
// Parameters:
//   - ctx: bounds the query.
//   - roots: the folders.
//
// Returns:
//   - int: the count.
//   - error: the query failure.
func (s *Scanner) indexed(ctx context.Context, roots []string) (int, error) {
	if len(roots) == 0 {
		return 0, nil
	}

	args := make([]any, 0, len(roots))
	for _, root := range roots {
		args = append(args, root)
	}

	marks := strings.TrimSuffix(strings.Repeat("?,", len(roots)), ",")

	var count int

	err := s.db.Read().QueryRowContext(ctx, "SELECT COUNT(*) FROM tracks WHERE root IN ("+marks+")", args...).
		Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count indexed tracks: %w", err)
	}

	return count, nil
}

// counter returns what a scan's walks call for each audio file they come to. The call counts the
// files of every folder of the scan. It reports the count to the scan's progress, if any.
//
// Returns:
//   - func(): the call for each file.
func (s *Scanner) counter() func() {
	found := 0

	return func() {
		found++

		if s.progress != nil {
			s.progress(found)
		}
	}
}
