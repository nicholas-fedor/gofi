// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"errors"
	"fmt"
)

// ErrUnknownBackend is returned by [Open] for a backend other than keyring or file.
var ErrUnknownBackend = errors.New("unknown secrets backend")

// Open returns the store the user chose. It never picks another backend on its own.
//
// Parameters:
//   - backend: [BackendKeyring] or [BackendFile].
//   - path: the secrets file, used by the file backend.
//   - ask: asks for the file's passphrase on first use.
//
// Returns:
//   - Store: the store.
//   - error: [ErrUnknownBackend].
func Open(backend, path string, ask Prompter) (Store, error) { //nolint:ireturn // The backend is chosen at run time.
	switch backend {
	case BackendKeyring:
		return NewKeyring(DefaultTimeout), nil
	case BackendFile:
		return NewFile(path, ask, FileOptions{WorkFactor: 0}), nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownBackend, backend)
	}
}
