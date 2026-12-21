// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers the episodes flags. They list 20 episodes by default and take the limit in either
// form.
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

// TestBindAddExportPlay covers the add, export, and play flags. They are off and empty by default,
// and set when given, with the episode in either form.
func TestBindAddExportPlay(t *testing.T) {
	t.Parallel()

	var (
		add    AddFlags
		export ExportFlags
		play   PlayFlags
	)

	set := pflag.NewFlagSet("podcast", pflag.ContinueOnError)
	add.Bind(set)
	export.Bind(set)
	play.Bind(set)
	assert.False(t, add.Private)
	assert.False(t, export.WithCredentials)
	assert.Empty(t, play.Episode)

	require.NoError(t, set.Parse([]string{"--private", "--with-credentials", "--episode", "3"}))
	assert.True(t, add.Private)
	assert.True(t, export.WithCredentials)
	assert.Equal(t, "3", play.Episode)

	require.NoError(t, set.Parse([]string{"-e", "Kerala"}))
	assert.Equal(t, "Kerala", play.Episode)
}
