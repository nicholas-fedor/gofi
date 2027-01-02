// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mp4test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestBox covers a box of each header.
func TestBox(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "\x00\x00\x00\x0cftypisom", string(Box("ftyp", []byte("is"), []byte("om"))))
	assert.Equal(t, "\x00\x00\x00\x01mdat\x00\x00\x00\x00\x00\x00\x00\x12ab", string(LargeBox("mdat", []byte("ab"))))
}
