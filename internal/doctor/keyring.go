// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"fmt"
	"runtime"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// KeyringProbe asks the OS keyring whether it answers. It reads only an item gofi never writes,
// so it reads no credential and writes nothing. A locked keyring may ask to be unlocked, as it
// does when gofi opens it. [secrets.Keyring.Check] is the production implementation, the same
// check gofi makes as it opens the keyring.
type KeyringProbe func(ctx context.Context) error

// keyringTimeout bounds the keyring check as long as gofi waits for the keyring itself, which
// may be showing an unlock prompt.
const keyringTimeout = secrets.DefaultTimeout

// checkKeyring reports whether the OS keyring answers: Secret Service on the session bus on
// Linux, the Keychain on macOS, and Credential Manager on Windows. While the secrets.backend
// setting selects the encrypted file, gofi stores nothing in the keyring. The probe does not run
// then.
//
// Parameters:
//   - ctx: bounds the check.
//   - probe: asks the keyring.
//   - backend: the secrets.backend setting, [secrets.BackendKeyring] or [secrets.BackendFile].
//
// Returns:
//   - Check: the result, failed when the keyring that holds gofi's credentials does not answer.
func checkKeyring(ctx context.Context, probe KeyringProbe, backend string) Check {
	check := Check{Err: nil, Name: "keyring", Detail: "", Warn: ""}

	switch backend {
	case secrets.BackendFile:
		check.Detail = "not used, credentials are in the encrypted file"

		return check
	default:
		// The credentials are in the keyring.
	}

	ctx, cancel := context.WithTimeout(ctx, keyringTimeout)
	defer cancel()

	store := keyringName(runtime.GOOS)

	err := probe(ctx)
	if err != nil {
		check.Err = fmt.Errorf("%s: %w (run gofi auth init --backend file to use an encrypted file instead)",
			store, err)

		return check
	}

	check.Detail = store

	return check
}

// keyringName names the OS keyring of a system.
//
// Parameters:
//   - goos: the system, as [runtime.GOOS] names it.
//
// Returns:
//   - string: the keyring's name.
func keyringName(goos string) string {
	switch goos {
	case "linux":
		return "Secret Service on the session bus"
	case "darwin":
		return "macOS Keychain"
	case "windows":
		return "Windows Credential Manager"
	default:
		return "OS keyring"
	}
}
