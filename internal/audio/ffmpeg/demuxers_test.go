// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ffmpeg

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// TestDemuxers covers every codec gofi may hand ffmpeg having a demuxer that reads it, so a new
// codec without one fails here rather than in playback. Every codec with a label counts. It also
// covers the whitelist naming each demuxer once, in order.
func TestDemuxers(t *testing.T) {
	t.Parallel()

	for codec := media.CodecUnknown + 1; codec.String() != ""; codec++ {
		assert.NotEmpty(t, demuxers[codec], "codec %s has no demuxer", codec)
	}

	names := strings.Split(formatWhitelist, ",")
	assert.True(t, slices.IsSorted(names), "the whitelist is in order")
	assert.Len(t, slices.Compact(slices.Clone(names)), len(names), "each demuxer is named once")

	for _, names := range demuxers {
		for _, name := range names {
			assert.Contains(t, strings.Split(formatWhitelist, ","), name)
		}
	}
}
