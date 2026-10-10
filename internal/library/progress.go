// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
)

// ScanCounted counts the audio files of roots as [Scanner.Count] does, then indexes them as
// [Scanner.Scan] does, handing progress each audio file the scan's walks come to, changed or
// not, with how many they have come to so far and how many the count found. Scan calls progress
// on the goroutine that called ScanCounted, once per file, so progress returns quickly.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - roots: the folders.
//   - progress: receives how many audio files the scan has come to, and how many there are.
//
// Returns:
//   - Result: what the scan found.
//   - error: the cancellation of ctx, or the scan failure.
func (s *Scanner) ScanCounted(ctx context.Context, roots []string, progress func(found, total int)) (Result, error) {
	counted, err := s.Count(ctx, roots)
	if err != nil {
		return Result{}, err
	}

	s.progress = func(found int) { progress(found, counted.Files) }
	defer func() { s.progress = nil }()

	return s.Scan(ctx, roots)
}

// counter returns what a scan's walks call for each audio file they come to: it counts the files
// of every folder of the scan, and reports the count to the scan's progress, if any.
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
