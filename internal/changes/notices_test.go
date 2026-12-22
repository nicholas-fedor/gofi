// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package changes

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
)

// TestNotices covers who gets a notice:
//   - nobody, when nothing is subscribed. A later subscription does not get it either.
//   - each subscription, which gets the latest when it takes them slower than they are sent.
//   - not a subscription whose context ended.
func TestNotices(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		notices := NewNotices()
		notices.Send("Track 1", "")

		ctx, cancel := context.WithCancel(t.Context())
		first, second := notices.Subscribe(ctx), notices.Subscribe(t.Context())

		assert.Empty(t, first, "a notice sent before is gone")

		notices.Send("Track 2", "Album")
		assert.Equal(t, Notice{Title: "Track 2", Body: "Album"}, <-first)

		notices.Send("Track 3", "")
		assert.Equal(t, Notice{Title: "Track 3", Body: ""}, <-second, "the latest replaces the one not taken")
		assert.Equal(t, Notice{Title: "Track 3", Body: ""}, <-first)

		cancel()
		synctest.Wait()
		notices.Send("Track 4", "")

		assert.Empty(t, first, "the subscription ended")
		assert.Len(t, second, 1)
	})
}
