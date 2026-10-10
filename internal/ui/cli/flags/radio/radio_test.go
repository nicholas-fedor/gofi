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

	require.NoError(t, set.Parse([]string{"--genre", "Ambient / downtempo", "--country", "US"}))
	assert.Equal(t, "Ambient / downtempo", flags.Genre)
	assert.Equal(t, "US", flags.Country)
}
