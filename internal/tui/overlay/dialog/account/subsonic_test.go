// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestSubsonic covers the Navidrome / Subsonic declaration: the password and API key methods in
// the order the switch goes through them, each with the switch beside Test, both sized for the
// password's three fields, and the API key kept by an edit that leaves it empty, as the kind
// declares.
func TestSubsonic(t *testing.T) {
	t.Parallel()

	kind := Subsonic()
	require.Len(t, kind.Methods, 2)

	password, key := kind.Methods[0], kind.Methods[1]
	assert.Equal(t, signin.MethodPassword, password.Name)
	assert.Equal(t, signin.MethodAPIKey, key.Name)
	assert.Equal(t, []string{TestControl, SwitchControl}, password.leftNames())
	assert.Equal(t, []string{TestControl, SwitchControl}, key.leftNames())
	assert.Equal(t, subsonicRows, kind.Rows)

	names := make([]string, 0, len(key.Fields))
	for _, field := range key.Fields {
		names = append(names, field.Name)
	}

	assert.Equal(t, []string{signin.FieldURL, signin.FieldAPIKey}, names)
	assert.True(t, key.Fields[1].Secret)

	deps := Deps{Accounts: accountstest.NewAccounts(t)}
	declared, err := signin.MethodNamed(withDeclaration(deps.Accounts, kind).Decl.Methods, signin.MethodAPIKey)
	require.NoError(t, err)
	assert.True(t, declared.Fields[1].Kept)
}
