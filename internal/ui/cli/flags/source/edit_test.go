// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBindEdit covers the edit flags defaulting to changing nothing and taking values, with
// --password a switch that never takes the password itself.
func TestBindEdit(t *testing.T) {
	t.Parallel()

	var flags EditFlags

	set := pflag.NewFlagSet("edit", pflag.ContinueOnError)
	flags.Bind(set)
	assert.Equal(t, EditFlags{}, flags)

	require.NoError(t, set.Parse([]string{
		"--name", "den", "--url", "https://jf.example", "-u", "nick", "--password", "--quick-connect",
		"--cookies-from-browser", "zen:Work", "--google", "--no-account", "--sign-in",
	}))
	assert.Equal(t, EditFlags{
		Name: "den", URL: "https://jf.example", User: "nick", Cookies: "zen:Work", Password: true,
		QuickConnect: true, Google: true, NoAccount: true, SignIn: true,
	}, flags)

	require.Error(t, set.Parse([]string{"--password=secret"}), "the password is never a flag value")
}
