// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package librarycli

import (
	"fmt"
	"io"
	"time"
)

// progressPrinter prints how far a scan has come, at most once each progressEvery and none in
// the first one, so a quick scan prints only its summary.
type progressPrinter struct {
	// next is the earliest time the next line prints.
	next time.Time
	// out is where the lines go.
	out io.Writer
}

// progressEvery is the least time between two lines of a scan's progress.
const progressEvery = time.Second

// newProgressPrinter returns the printer of a scan that started at start.
//
// Parameters:
//   - out: where the lines go.
//   - start: when the scan started.
//
// Returns:
//   - *progressPrinter: the printer, which prints its first line a second after start.
func newProgressPrinter(out io.Writer, start time.Time) *progressPrinter {
	return &progressPrinter{next: start.Add(progressEvery), out: out}
}

// report prints how far the scan has come, unless a line printed within the last progressEvery.
// The line is a courtesy, so a failed write is ignored and the scan goes on.
//
// Parameters:
//   - found: how many audio files the scan has come to.
//   - total: how many audio files the scan's count found, which files added since can pass.
func (p *progressPrinter) report(found, total int) {
	now := time.Now()
	if now.Before(p.next) {
		return
	}

	p.next = now.Add(progressEvery)

	_, _ = fmt.Fprintf(p.out, "Scanning %d of %d files\n", found, max(found, total))
}
