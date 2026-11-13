// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestEntryLength covers an entry's length in the up next lists. A live entry shows live. Any
// other entry shows its length, or 0:00 when it is unknown.
func TestEntryLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, LiveLength, EntryLength(&queue.Item{Source: source.RadioKey}))
	assert.Equal(t, "6:05", EntryLength(&queue.Item{Source: source.LocalKey, Duration: 6*time.Minute + 5*time.Second}))
	assert.Equal(t, "0:00", EntryLength(&queue.Item{Source: source.LocalKey}))
}
