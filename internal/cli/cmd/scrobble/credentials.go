// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// errNoAnswer is returned when a credential the user gave is empty.
var errNoAnswer = errors.New("nothing was entered")

// askCredential asks for one credential and refuses an empty answer.
//
// Parameters:
//   - ctx: bounds the question.
//   - asker: asks it.
//   - label: the question.
//
// Returns:
//   - secrets.Secret: the answer.
//   - error: a refusal of an empty answer, or the prompt failure.
func askCredential(ctx context.Context, asker secrets.Asker, label string) (secrets.Secret, error) {
	answer, err := asker(label)(ctx)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("ask %s%w", label, err)
	}

	if answer.Empty() {
		return secrets.Secret{}, fmt.Errorf("%s%w", label, errNoAnswer)
	}

	return answer, nil
}
