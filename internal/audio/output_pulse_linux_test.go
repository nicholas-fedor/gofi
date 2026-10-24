// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux && !e2e

package audio

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestWithin covers the wait for a sound server to start a stream: a start that returns in time
// passes, and one that is still waiting at the limit fails rather than holding up its caller.
func TestWithin(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		assert.True(t, within(func() { time.Sleep(time.Second) }, pulseStartTimeout))

		release := make(chan struct{})

		assert.False(t, within(func() { <-release }, pulseStartTimeout))

		// The bubble ends only once every goroutine in it has, the stuck start's too.
		close(release)
		synctest.Wait()
	})
}
