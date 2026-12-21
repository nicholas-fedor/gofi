// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers the history and history clear flags, with the default limit and no --yes, and
// with both set in their long and short forms.
func TestBind(t *testing.T) {
	t.Parallel()

	// tests lists each command line and the flags it sets.
	tests := []struct {
		// name names the case.
		name string
		// args is the command line.
		args []string
		// limit is the limit it sets.
		limit int
		// yes is whether it sets --yes.
		yes bool
	}{
		{name: "none", args: nil, limit: defaultLimit, yes: false},
		{name: "long", args: []string{"--limit", "5", "--yes"}, limit: 5, yes: true},
		{name: "short", args: []string{"-n", "0", "-y"}, limit: 0, yes: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				list     Flags
				clearing ClearFlags
			)

			set := pflag.NewFlagSet("history", pflag.ContinueOnError)
			list.Bind(set)
			clearing.Bind(set)

			require.NoError(t, set.Parse(tt.args))
			assert.Equal(t, tt.limit, list.Limit)
			assert.Equal(t, tt.yes, clearing.Yes)
		})
	}
}
