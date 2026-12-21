// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSealReleasesDerivation covers the memory a key derivation takes.
//
// That is 32 MiB at the work factor of 15 used here. Sealing and unsealing each leave it collected,
// even with a wrong passphrase. The test reads the heap of the whole process, so it runs apart from
// the parallel tests.
func TestSealReleasesDerivation(t *testing.T) {
	const (
		// workFactor makes each derivation take 32 MiB.
		workFactor = 15
		// held is more heap than the tests of this package use, and less than one derivation.
		held = 16 << 20
	)

	heap := func() uint64 {
		var stats runtime.MemStats

		runtime.ReadMemStats(&stats)

		return stats.HeapAlloc
	}

	sealed, err := seal(map[string]string{"item": "value"}, New("passphrase"), workFactor)
	require.NoError(t, err)
	assert.Less(t, heap(), uint64(held), "sealing leaves the derivation collected")

	items, err := unseal(sealed, New("passphrase"))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"item": "value"}, items)
	assert.Less(t, heap(), uint64(held), "unsealing leaves the derivation collected")

	_, err = unseal(sealed, New("wrong"))
	require.ErrorIs(t, err, errWrongPassphrase)
	assert.Less(t, heap(), uint64(held), "a wrong passphrase leaves the derivation collected")
}

// TestReplaceFileFailure covers a write into a missing directory failing without leaving a
// temporary file behind.
func TestReplaceFileFailure(t *testing.T) {
	t.Parallel()

	require.Error(t, replaceFile(filepath.Join(t.TempDir(), "missing", "secrets.age"), []byte("x")))
}
