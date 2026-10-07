// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package status

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers --json and --follow defaulting to off and turning on when given.
func TestBind(t *testing.T) {
	t.Parallel()

	var flags Flags

	set := pflag.NewFlagSet("status", pflag.ContinueOnError)
	flags.Bind(set)
	assert.False(t, flags.JSON)
	assert.False(t, flags.Follow)

	require.NoError(t, set.Parse([]string{"--json", "-f"}))
	assert.True(t, flags.JSON)
	assert.True(t, flags.Follow)
}
