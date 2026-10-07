// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package version

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers the defaults and the long and short flag forms.
func TestBind(t *testing.T) {
	t.Parallel()

	// tests lists version arguments and the flags they bind.
	tests := []struct {
		name string
		args []string
		want Flags
	}{
		{name: "defaults", want: Flags{JSON: false, Verbose: false}},
		{name: "json", args: []string{"--json"}, want: Flags{JSON: true, Verbose: false}},
		{name: "verbose", args: []string{"--verbose"}, want: Flags{JSON: false, Verbose: true}},
		{name: "short verbose", args: []string{"-v"}, want: Flags{JSON: false, Verbose: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			flags := pflag.NewFlagSet("test", pflag.ContinueOnError)

			var vf Flags
			vf.Bind(flags)
			require.NoError(t, flags.Parse(tt.args))

			assert.Equal(t, tt.want, vf)
		})
	}
}
