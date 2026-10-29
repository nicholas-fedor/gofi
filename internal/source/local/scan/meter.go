// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

// meter tells how far a whole scan of the music folders has come, in percent. It tells once as
// the scan starts and each time its percentage changes. It tells once more as the scan ends.
type meter struct {
	// report hears the percentage, and whether the scan runs.
	report func(percent int, running bool)
	// next receives each step too, such as the progress gofi local scan streams, or is nil.
	next func(found, total int)
	// percent is the percentage last reported.
	percent int
}

// fullPercent is how far a scan that came to every file has come.
const fullPercent = 100

// newMeter returns a meter of a scan that has not started.
//
// Parameters:
//   - report: hears the percentage, and whether the scan runs.
//   - next: receives each step too, or is nil.
//
// Returns:
//   - *meter: the meter.
func newMeter(report func(percent int, running bool), next func(found, total int)) *meter {
	return &meter{report: report, next: next, percent: 0}
}

// begin reports that a scan started.
func (m *meter) begin() {
	m.percent = 0

	m.report(0, true)
}

// end reports that the scan ended, whether or not it failed.
func (m *meter) end() {
	m.report(m.percent, false)
}

// step takes in how far the scan has come, and reports when its percentage changed.
//
// Parameters:
//   - found: how many audio files the scan has come to.
//   - total: how many the count found.
func (m *meter) step(found, total int) {
	if m.next != nil {
		m.next(found, total)
	}

	percent := fullPercent
	if total > 0 {
		percent = min(found*fullPercent/total, fullPercent)
	}

	if percent == m.percent {
		return
	}

	m.percent = percent

	m.report(percent, true)
}
