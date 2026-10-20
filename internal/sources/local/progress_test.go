// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestScanCounted covers a first scan reporting each audio file it comes to, counted across its
// folders, against as many as its count found, a rescan with every file unchanged reporting
// them all again against as many tracks as the index holds, which saves the count, and a plain
// scan afterwards reporting nothing.
func TestScanCounted(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scanner := NewScanner(db)

	counted, err := scanner.Count(t.Context(), []string{root})
	require.NoError(t, err)
	require.Positive(t, counted.Files)

	want := counted.Files

	for _, pass := range []string{"first scan", "rescan"} {
		var found, totals []int

		res, scanErr := scanner.ScanCounted(t.Context(), []string{root}, func(at, total int) {
			found, totals = append(found, at), append(totals, total)
		})
		require.NoError(t, scanErr, pass)
		require.Len(t, found, counted.Files, pass)
		assert.Equal(t, counted.Files, res.Added+res.Updated+res.Unchanged+res.Failed, pass)

		for i := range found {
			assert.Equal(t, i+1, found[i], pass)
			assert.Equal(t, want, totals[i], pass)
		}

		// A file that does not read is counted but never indexed.
		want = res.Added + res.Updated + res.Unchanged
	}

	_, err = scanner.Scan(t.Context(), []string{root})
	require.NoError(t, err, "a plain scan has no progress to report to")
}

// TestScanCountedCanceled covers a scan whose context is already canceled, which fails in the
// count and reports nothing.
func TestScanCountedCanceled(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := NewScanner(db).ScanCounted(ctx, []string{root}, func(int, int) { t.Error("no progress") })
	require.ErrorIs(t, err, context.Canceled)
}
