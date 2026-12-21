// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers the target and list flags. They are off or empty by default, and set when given
// in their long and short forms.
func TestBind(t *testing.T) {
	t.Parallel()

	// tests lists each command line and the flags it sets.
	tests := []struct {
		// name names the case.
		name string
		// args is the command line.
		args []string
		// want are the target flags it sets.
		want TargetFlags
		// kind is the kind it lists.
		kind string
	}{
		{name: "none", args: nil, want: TargetFlags{}, kind: ""},
		{
			name: "long", args: []string{"--current", "--album", "--artist", "--station", "Groove Salad", "--kind", "album"},
			want: TargetFlags{Station: "Groove Salad", Current: true, Album: true, Artist: true}, kind: "album",
		},
		{
			name: "short", args: []string{"-c", "-s", "Drone Zone", "-k", "station"},
			want: TargetFlags{Station: "Drone Zone", Current: true}, kind: "station",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				target TargetFlags
				list   ListFlags
			)

			set := pflag.NewFlagSet("favorite", pflag.ContinueOnError)
			target.Bind(set)
			list.Bind(set)

			require.NoError(t, set.Parse(tt.args))
			assert.Equal(t, tt.want, target)
			assert.Equal(t, tt.kind, list.Kind)
		})
	}
}
