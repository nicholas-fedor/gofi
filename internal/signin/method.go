// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import "github.com/nicholas-fedor/gofi/internal/secrets"

// Method is one way a kind of source signs in. It holds what the user gives for it, as a form or
// a command asks for it.
type Method struct {
	// Name identifies the method, as the kind's Begin takes it.
	Name string
	// Label names the method as a form shows it, such as Password or Quick Connect.
	Label string
	// Fields are what the user gives for the method, in the order a form asks for them.
	Fields []Field
}

// Field is one thing the user gives a sign-in method, such as the server's address.
type Field struct {
	// Name is the key the kind's Begin reads the field under. The key is in [Inputs.Text], or
	// in [Inputs.Secrets] for a secret.
	Name string
	// Label names the field as a form shows it, such as Server address.
	Label string
	// Secret reports whether the field is a secret, which is never shown and reaches no store but
	// the secrets store.
	Secret bool
	// Optional reports whether the method signs in without the field.
	Optional bool
}

// Inputs returns what the user gives the method, by its declared fields. Each text field gets its
// value, or "" when values leaves it out. Each secret field that given holds is kept. A value for
// a field the method does not declare is left out.
//
// Parameters:
//   - values: the text fields' values, by field name.
//   - given: the secret fields' values, by field name.
//
// Returns:
//   - *Inputs: the inputs.
func (m *Method) Inputs(values map[string]string, given map[string]secrets.Secret) *Inputs {
	in := &Inputs{Text: map[string]string{}, Secrets: map[string]secrets.Secret{}}

	for _, field := range m.Fields {
		if !field.Secret {
			in.Text[field.Name] = values[field.Name]

			continue
		}

		if secret, ok := given[field.Name]; ok {
			in.Secrets[field.Name] = secret
		}
	}

	return in
}
