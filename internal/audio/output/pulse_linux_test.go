// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package output

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestWithin covers the wait for a sound server to start a stream, which passes a start that
// returns in time and fails one still waiting at the limit rather than holding up its caller.
func TestWithin(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		assert.True(t, within(func() { time.Sleep(time.Second) }, pulseStartTimeout))

		release := make(chan struct{})

		assert.False(t, within(func() { <-release }, pulseStartTimeout))

		// The bubble ends only once every goroutine in it has, even the stuck start's.
		close(release)
		synctest.Wait()
	})
}
