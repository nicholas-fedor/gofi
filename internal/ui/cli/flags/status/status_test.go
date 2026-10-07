// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package status

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers --json defaulting to off and turning on when given.
func TestBind(t *testing.T) {
	t.Parallel()

	var flags Flags

	set := pflag.NewFlagSet("status", pflag.ContinueOnError)
	flags.Bind(set)
	assert.False(t, flags.JSON)

	require.NoError(t, set.Parse([]string{"--json"}))
	assert.True(t, flags.JSON)
}
