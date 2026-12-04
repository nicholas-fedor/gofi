// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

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
	assert.Empty(t, flags.Genre)
	assert.Empty(t, flags.Country)
	assert.Empty(t, flags.Logo)
	assert.Empty(t, flags.FromBrowser)

	require.NoError(t, set.Parse([]string{
		"--genre", "Ambient / downtempo", "--country", "US", "--logo", "https://somafm.com/logo.png",
		"--from-browser", "960e57c5",
	}))
	assert.Equal(t, "Ambient / downtempo", flags.Genre)
	assert.Equal(t, "US", flags.Country)
	assert.Equal(t, "https://somafm.com/logo.png", flags.Logo)
	assert.Equal(t, "960e57c5", flags.FromBrowser)
}
