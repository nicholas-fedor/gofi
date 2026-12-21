// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"io"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPlayFlagsBind covers the default rate, an explicit rate, and a rate that is not a number.
func TestPlayFlagsBind(t *testing.T) {
	t.Parallel()

	// tests lists play arguments and the sample rate they bind, or whether parsing fails.
	tests := []struct {
		name    string
		args    []string
		want    int
		wantErr bool
	}{
		{name: "default", want: 0},
		{name: "explicit", args: []string{"--rate", "48000"}, want: 48000},
		{name: "not a number", args: []string{"--rate", "fast"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
			flags.SetOutput(io.Discard)

			var pf PlayFlags
			pf.Bind(flags)

			err := flags.Parse(tt.args)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, pf.SampleRate)
		})
	}
}
