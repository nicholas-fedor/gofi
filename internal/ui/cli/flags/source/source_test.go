// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers the add flags defaulting to empty and taking values.
func TestBind(t *testing.T) {
	t.Parallel()

	var flags AddFlags

	set := pflag.NewFlagSet("add", pflag.ContinueOnError)
	flags.Bind(set)
	assert.Empty(t, flags.User)
	assert.False(t, flags.APIKey)

	require.NoError(t, set.Parse([]string{"-u", "nick", "--api-key"}))
	assert.Equal(t, "nick", flags.User)
	assert.True(t, flags.APIKey)
}

// TestBindJellyfin covers the Jellyfin flags defaulting to a password login and taking a user
// or Quick Connect.
func TestBindJellyfin(t *testing.T) {
	t.Parallel()

	var flags JellyfinFlags

	set := pflag.NewFlagSet("jellyfin", pflag.ContinueOnError)
	flags.Bind(set)
	assert.Empty(t, flags.User)
	assert.False(t, flags.QuickConnect)

	require.NoError(t, set.Parse([]string{"-u", "nick", "--quick-connect"}))
	assert.Equal(t, "nick", flags.User)
	assert.True(t, flags.QuickConnect)
}
