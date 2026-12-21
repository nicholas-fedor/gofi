// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestMethodInputs covers the inputs a method takes. It takes each declared text field's value, ""
// for one left out, and each declared secret given. It takes nothing the method does not declare.
func TestMethodInputs(t *testing.T) {
	t.Parallel()

	method := Method{Name: "password", Label: "Password", Fields: []Field{
		{Name: FieldURL, Label: "Server address", Secret: false, Optional: false},
		{Name: FieldUser, Label: "User", Secret: false, Optional: true},
		{Name: FieldPassword, Label: "Password", Secret: true, Optional: false},
		{Name: "key", Label: "Key", Secret: true, Optional: true},
	}}

	in := method.Inputs(
		map[string]string{FieldURL: "https://music.example", "other": "left out"},
		map[string]secrets.Secret{FieldPassword: secrets.New("hunter2"), "stray": secrets.New("x")},
	)

	assert.Equal(t, map[string]string{FieldURL: "https://music.example", FieldUser: ""}, in.Text)
	assert.Equal(t, map[string]secrets.Secret{FieldPassword: secrets.New("hunter2")}, in.Secrets)
}

// TestMethodNamed covers finding a kind's method by its name, and a name no method has.
func TestMethodNamed(t *testing.T) {
	t.Parallel()

	methods := []Method{{Name: MethodPassword, Label: "Password"}, {Name: MethodAPIKey, Label: "API key"}}

	found, err := MethodNamed(methods, MethodAPIKey)
	require.NoError(t, err)
	assert.Equal(t, "API key", found.Label)

	_, err = MethodNamed(methods, "nothing")
	require.ErrorIs(t, err, ErrUnknownMethod)
}

// TestCredentialFieldNames pins the names of the credential fields the kinds share. Each name is
// also part of its item's name in the secrets store, so a change would orphan the credentials gofi
// stored.
func TestCredentialFieldNames(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "password", FieldPassword)
	assert.Equal(t, "apikey", FieldAPIKey)
	assert.Equal(t, "client-id", FieldClientID)
	assert.Equal(t, "client-secret", FieldClientSecret)
	assert.Equal(t, "refresh-token", FieldRefreshToken)
	assert.Equal(t, "source/3/client-id", secrets.Item(3, FieldClientID))
}
