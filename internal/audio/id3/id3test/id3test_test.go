// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTag covers a tag with a frame of each version. The size of an ID3v2.4 frame has seven bits a byte, as
// that of a tag does.
func TestTag(t *testing.T) {
	t.Parallel()

	text := string(make([]byte, 200))

	for version, want := range map[byte]string{
		2: "ID3\x02\x00\x80\x00\x00\x01\x4eTT2\x00\x00\xc8",
		3: "ID3\x03\x00\x80\x00\x00\x01\x52TIT2\x00\x00\x00\xc8\x00\x01",
		4: "ID3\x04\x00\x80\x00\x00\x01\x52TIT2\x00\x00\x01\x48\x00\x01",
	} {
		t.Run(fmt.Sprintf("version %d", version), func(t *testing.T) {
			t.Parallel()

			id := "TIT2"
			if version == version2 {
				id = "TT2"
			}

			assert.Equal(t, want+text, string(Tag(version, 0x80, Frame(version, id, 1, text))))
		})
	}
}
