// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestMethodInputs covers the inputs a method takes: each declared text field's value, "" for one
// left out, each declared secret given, and nothing the method does not declare.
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
