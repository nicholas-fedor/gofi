// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers the import flags defaulting to adjusting the colors and keeping them with
// --keep-original.
func TestBind(t *testing.T) {
	t.Parallel()

	var flags ImportFlags

	set := pflag.NewFlagSet("import", pflag.ContinueOnError)
	flags.Bind(set)
	assert.False(t, flags.KeepOriginal)

	require.NoError(t, set.Parse([]string{"--keep-original"}))
	assert.True(t, flags.KeepOriginal)
}
