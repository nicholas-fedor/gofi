// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestKinds covers the kinds' names, which round trip through ParseKind. It also covers the names
// no kind has. Any is among them, as it stands for every kind and is no kind of its own.
func TestKinds(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(Kinds()))

	for _, kind := range Kinds() {
		parsed, err := ParseKind(kind.String())
		require.NoError(t, err)
		assert.Equal(t, kind, parsed)

		names = append(names, kind.String())
	}

	assert.Equal(t, []string{"track", "album", "artist", "station"}, names)
	assert.Equal(t, "any", AnyKind.String())
	assert.Equal(t, "unknown", Kind(9).String())

	for _, name := range []string{"any", "playlist", "", "Track"} {
		_, err := ParseKind(name)
		require.ErrorIs(t, err, ErrBadKind, name)
	}
}
