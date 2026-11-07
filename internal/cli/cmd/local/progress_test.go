// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestProgressPrinter covers these cases:
//   - a scan's progress printed at most once a second and not in the first one.
//   - a count that files added since the scan started pass.
//   - a failed write ignored.
func TestProgressPrinter(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var out strings.Builder

		progress := newProgressPrinter(&out, time.Now())

		progress.report(1, 10)
		assert.Empty(t, out.String(), "a quick scan prints only its summary")

		time.Sleep(progressEvery)
		progress.report(4, 10)
		progress.report(5, 10)
		assert.Equal(t, "Scanning 4 of 10 files\n", out.String())

		time.Sleep(progressEvery)
		progress.report(12, 10)
		assert.Equal(t, "Scanning 4 of 10 files\nScanning 12 of 12 files\n", out.String())

		failing := newProgressPrinter(failWriter{}, time.Now().Add(-progressEvery))
		failing.report(1, 1)
	})
}
