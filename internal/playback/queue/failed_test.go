// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// errMissing is the failure of an entry whose file is gone.
var errMissing = errors.New("missing")

// TestFailed covers reading the failed entries out of a state's error. The errors are one failure,
// several joined in order, a failure wrapped once more, and ones that name no entry.
func TestFailed(t *testing.T) {
	t.Parallel()

	first := &PlayError{Err: errMissing, Op: "open", Title: "gone", ID: 3}
	second := &PlayError{Err: errMissing, Op: "play", Title: "lost", ID: 7}

	for name, tc := range map[string]struct {
		err  error
		want []uint64
	}{
		"none":    {err: nil, want: nil},
		"other":   {err: errMissing, want: nil},
		"one":     {err: first, want: []uint64{3}},
		"joined":  {err: errors.Join(first, errMissing, second), want: []uint64{3, 7}},
		"wrapped": {err: fmt.Errorf("play: %w", second), want: []uint64{7}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, Failed(tc.err))
		})
	}
}
