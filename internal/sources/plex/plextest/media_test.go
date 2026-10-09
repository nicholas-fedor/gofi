// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFilePart covers a generated track's file, which streams from a part key made from the
// track's ID.
func TestFilePart(t *testing.T) {
	t.Parallel()

	assert.Equal(t, fakePart{Key: "/library/parts/330/1/file.flac", Container: "flac", Size: trackSize}, filePart("330"))
}
