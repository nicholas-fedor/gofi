// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestLinkHolder covers the holder of the source that plays links: it holds the first source
// offered and keeps it, takes no nil source, and a nil holder holds nothing.
func TestLinkHolder(t *testing.T) {
	t.Parallel()

	first, second := fakeLinker{start: 1}, fakeLinker{start: 2}

	holder := newLinkHolder(nil)
	assert.Nil(t, holder.current())

	holder.offer(nil)
	assert.Nil(t, holder.current(), "a nil source is not taken")

	holder.offer(first)
	holder.offer(second)
	assert.Equal(t, first, holder.current(), "the first source keeps the links")

	var none *linkHolder

	none.offer(first)
	assert.Nil(t, none.current())
}
