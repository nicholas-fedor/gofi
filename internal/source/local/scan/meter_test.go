// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestMeter covers how far a whole scan has come. It is told once as the scan starts, once per
// change of its percentage and once as it ends. Each step is handed on. A count that found no
// file is at the end at once.
func TestMeter(t *testing.T) {
	t.Parallel()

	var (
		reports []meterReport
		steps   int
	)

	report := func(percent int, running bool) {
		reports = append(reports, meterReport{percent: percent, running: running})
	}

	progress := newMeter(report, func(int, int) { steps++ })

	progress.begin()
	progress.step(1, 3)
	progress.step(1, 3)
	progress.step(3, 3)
	progress.step(4, 3)
	progress.end()

	assert.Equal(t, []meterReport{
		{percent: 0, running: true},
		{percent: 33, running: true},
		{percent: 100, running: true},
		{percent: 100, running: false},
	}, reports)
	assert.Equal(t, 4, steps)

	reports = nil
	progress = newMeter(report, nil)

	progress.begin()
	progress.step(0, 0)
	assert.Equal(t, meterReport{percent: 100, running: true}, reports[len(reports)-1])
}
