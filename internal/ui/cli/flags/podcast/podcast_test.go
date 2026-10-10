// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers the episodes flags: 20 episodes by default, and the limit taken in either form.
func TestBind(t *testing.T) {
	t.Parallel()

	var flags EpisodesFlags

	set := pflag.NewFlagSet("episodes", pflag.ContinueOnError)
	flags.Bind(set)
	assert.Equal(t, 20, flags.Limit)

	require.NoError(t, set.Parse([]string{"--limit", "0"}))
	assert.Zero(t, flags.Limit)

	require.NoError(t, set.Parse([]string{"-n", "5"}))
	assert.Equal(t, 5, flags.Limit)
}
