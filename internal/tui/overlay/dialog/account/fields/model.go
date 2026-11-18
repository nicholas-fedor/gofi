// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fields

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// Set holds the fields of every method of a kind, each once, in the order they first appear.
//
// A secret stays in its field only until a call takes it, which wipes it.
//
// A Set holds no lock, so only the update loop may use it.
type Set struct {
	// fields are the kind's fields, in the order of the inputs.
	fields []kind.Field
	// inputs hold what each field holds, in the order of the fields.
	inputs []form.Input
}

// New returns the fields, each holding what it declares it opens with, with a secret masked unless
// it shows as it is typed. A secret opens empty.
//
// Parameters:
//   - fields: every field of the kind's methods, each once, as [kind.Kind.Fields] gives them.
//
// Returns:
//   - Set: the fields.
func New(fields []kind.Field) Set {
	inputs := make([]form.Input, 0, len(fields))

	for _, field := range fields {
		switch {
		case field.Secret && !field.Visible:
			inputs = append(inputs, form.NewMaskedInput())
		case field.Secret:
			inputs = append(inputs, form.NewInput(""))
		default:
			inputs = append(inputs, form.NewInput(field.Value))
		}
	}

	return Set{fields: slices.Clone(fields), inputs: inputs}
}

// Fill puts a source's address and user into the fields that take them.
//
// Parameters:
//   - src: the source.
func (s *Set) Fill(src *ask.Source) {
	for i, field := range s.fields {
		switch field.Name {
		case signin.FieldURL:
			s.inputs[i] = form.NewInput(src.URL)
		case signin.FieldUser:
			s.inputs[i] = form.NewInput(src.User)
		default:
			// The other fields start empty.
		}
	}
}

// Filled returns what the fields shown hold as the sign-in takes them, or the field left empty
// that the dialog needs.
//
// Parameters:
//   - shown: the fields the dialog shows, as the shown method lists them.
//   - needed: reports whether the dialog needs a field, which an empty one then refuses.
//
// Returns:
//   - *signin.Inputs: the fields, by their sign-in names, or nil when one the dialog needs is
//     empty.
//   - string: what the status line names of the first such field, or "".
func (s *Set) Filled(shown []kind.Field, needed func(field *kind.Field) bool) (*signin.Inputs, string) {
	in := &signin.Inputs{
		Text:        make(map[string]string, len(shown)),
		Secrets:     make(map[string]secrets.Secret, len(shown)),
		SignInAgain: false,
	}

	for i := range shown {
		field := &shown[i]

		input := s.Input(field.Name)
		if input.Empty() && needed(field) {
			return nil, field.What
		}

		if field.Secret {
			in.Secrets[field.Name] = secrets.New(input.Text())
		} else {
			in.Text[field.Name] = input.Text()
		}
	}

	return in, ""
}

// Given returns what the fields shown hold, as text, or the first one left empty.
//
// A method that waits on a code takes no secret.
//
// Parameters:
//   - shown: the fields the dialog shows, as the shown method lists them.
//
// Returns:
//   - *signin.Inputs: the fields, by their sign-in names, or nil when one is empty.
//   - string: what the status line names of the first empty field, or "".
func (s *Set) Given(shown []kind.Field) (*signin.Inputs, string) {
	in := &signin.Inputs{Text: map[string]string{}, Secrets: nil, SignInAgain: false}

	for _, field := range shown {
		input := s.Input(field.Name)
		if input.Empty() {
			return nil, field.What
		}

		in.Text[field.Name] = input.Text()
	}

	return in, ""
}

// Input returns the input of a field.
//
// Parameters:
//   - name: the field's sign-in name.
//
// Returns:
//   - *form.Input: the input, or nil for a field the kind has not.
func (s *Set) Input(name string) *form.Input {
	for i, field := range s.fields {
		if field.Name == name {
			return &s.inputs[i]
		}
	}

	return nil
}

// SecretGiven reports whether a secret field among those shown holds something.
//
// Parameters:
//   - shown: the fields the dialog shows, as the shown method lists them.
//
// Returns:
//   - bool: whether a secret is given.
func (s *Set) SecretGiven(shown []kind.Field) bool {
	for _, field := range shown {
		if field.Secret && !s.Input(field.Name).Empty() {
			return true
		}
	}

	return false
}

// Wipe empties the secret fields.
func (s *Set) Wipe() {
	for i, field := range s.fields {
		if field.Secret {
			s.inputs[i].Wipe()
		}
	}
}

// WipeHidden empties the secret fields that the fields shown leave out, as a switch to another
// method does.
//
// Parameters:
//   - shown: the fields the dialog shows, as the shown method lists them.
func (s *Set) WipeHidden(shown []kind.Field) {
	for i, field := range s.fields {
		if field.Secret && !slices.ContainsFunc(shown, func(now kind.Field) bool { return now.Name == field.Name }) {
			s.inputs[i].Wipe()
		}
	}
}
