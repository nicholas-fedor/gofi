// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package steps

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// errInputEnded is the failure of a terminal whose input ended.
var errInputEnded = errors.New("input ended")

// TestApprovePasted covers how a sign-in that takes a pasted address ends once the input ends,
// which leaves it to the browser:
//   - a browser that fails before the wait runs out fails as it is.
//   - a wait that runs out reads as not approved.
func TestApprovePasted(t *testing.T) {
	t.Parallel()

	errRefused := errors.New("refused")
	paste := signin.Prompt{Paste: func(context.Context, string) error { return nil }, URL: "https://example.com"}
	steps := Stepper{Prompt: func(prompt signin.Prompt) string { return prompt.URL + "\n" }, Several: nil}
	ended := func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) { return secrets.Secret{}, errInputEnded }
	}

	tests := []struct {
		name string
		flow *scriptedFlow
		want error
		not  error
		wait time.Duration
	}{
		{
			name: "browser failed",
			flow: &scriptedFlow{steps: []signin.Step{paste}, err: errRefused},
			want: errRefused,
			not:  ErrNotApproved,
			wait: time.Minute,
		},
		{
			name: "wait ran out",
			flow: &scriptedFlow{steps: []signin.Step{paste}},
			want: ErrNotApproved,
			not:  nil,
			wait: time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			_, err := steps.Take(t.Context(), &out, tt.flow, &Options{Ask: ended, Wait: tt.wait})
			require.ErrorIs(t, err, tt.want)

			if tt.not != nil {
				require.NotErrorIs(t, err, tt.not)
			}

			assert.Contains(t, out.String(), "https://example.com\n")
			assert.True(t, tt.flow.closed)
		})
	}
}
