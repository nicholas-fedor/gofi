// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// TestCalls covers the read's and the import's outcomes naming the dialog that asked and the
// call's number.
func TestCalls(t *testing.T) {
	t.Parallel()

	d := New(Deps{Importer: nil, Run: nil}, nil)

	owner, gen := readMsg{err: nil, owner: d, entries: nil, gen: 3}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(3), gen)

	owner, gen = ImportedMsg{Err: nil, Owner: d, Tally: stations.Tally{Added: 0, Skipped: 0}, Gen: 4}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(4), gen)
}
