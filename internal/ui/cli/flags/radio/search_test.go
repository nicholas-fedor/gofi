// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSearchBind covers the search flags' defaults, most voted first and twenty stations, and
// each flag taking its value.
func TestSearchBind(t *testing.T) {
	t.Parallel()

	var flags SearchFlags

	set := pflag.NewFlagSet("search", pflag.ContinueOnError)
	flags.Bind(set)
	assert.Equal(t, SearchFlags{Tag: "", Country: "", Language: "", Codec: "", Order: "votes", Limit: 20}, flags)

	require.NoError(t, set.Parse([]string{
		"--tag", "jazz", "--country", "FR", "--language", "french", "--codec", "AAC", "--order", "clicks",
		"--limit", "5",
	}))
	assert.Equal(t, SearchFlags{
		Tag: "jazz", Country: "FR", Language: "french", Codec: "AAC", Order: "clicks", Limit: 5,
	}, flags)
}

// TestBrowseBind covers the browse limit defaulting to every entry and taking a value.
func TestBrowseBind(t *testing.T) {
	t.Parallel()

	var flags BrowseFlags

	set := pflag.NewFlagSet("browse", pflag.ContinueOnError)
	flags.Bind(set)
	assert.Zero(t, flags.Limit)

	require.NoError(t, set.Parse([]string{"--limit", "10"}))
	assert.Equal(t, 10, flags.Limit)
}
