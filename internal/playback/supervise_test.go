// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
)

// runnerFunc runs as the function it is.
type runnerFunc func(ctx context.Context) error

// errStopped is the failure the failing runner returns.
var errStopped = errors.New("stopped early")

// Run calls the function.
//
// Parameters:
//   - ctx: passed to the function.
//
// Returns:
//   - error: what the function returns.
func (f runnerFunc) Run(ctx context.Context) error {
	return f(ctx)
}

// TestSupervise covers logging a controller that failed, and logging nothing for one that
// stopped with its context.
func TestSupervise(t *testing.T) {
	t.Parallel()

	// tests lists each runner's outcome with whether the log names the failure.
	tests := []struct {
		err    error
		name   string
		logged bool
	}{
		{name: "clean stop", err: nil, logged: false},
		{name: "failure", err: errStopped, logged: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			log := zerolog.New(&out)

			Supervise(t.Context(), runnerFunc(func(context.Context) error { return tt.err }), &log)

			if !tt.logged {
				assert.Empty(t, out.String())

				return
			}

			assert.Contains(t, out.String(), "controller stopped")
			assert.Contains(t, out.String(), errStopped.Error())
		})
	}
}
