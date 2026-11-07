// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFlagsBind covers --json, which has no shorthand and is off by default. It carries the
// command's help.
func TestFlagsBind(t *testing.T) {
	t.Parallel()

	var flags Flags

	set := pflag.NewFlagSet("status", pflag.ContinueOnError)
	flags.Bind(set, "Print the state as JSON")

	json := set.Lookup("json")
	require.NotNil(t, json)
	assert.Empty(t, json.Shorthand)
	assert.Equal(t, "false", json.DefValue)
	assert.Equal(t, "Print the state as JSON", json.Usage)

	require.NoError(t, set.Parse([]string{"--json"}))
	assert.True(t, flags.JSON)
}
