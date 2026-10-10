// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// fakeCredentials are the credentials the fakes of this package and of package plextest accept
// or hand out, and the prefixes of the tokens they number. gofi keeps them only in the encrypted
// secrets file, so none may reach any other file of a sandbox, the log and the database among
// them, in plaintext.
var fakeCredentials = []string{
	subsonicPassword, jellyfinPassword, jellyfinSecret, jellyfinToken,
	LastfmKey, LastfmSecret, LastfmSession,
	"account-token-", "server-token-", "transient-",
}

// ErrLeak is returned by [Term.Close] when a credential reached a file in the sandbox.
var ErrLeak = errors.New("a credential reached a file in the sandbox")

// Leaks lists the files in the sandbox, its log, database and caches among them, that hold one
// of values in plaintext.
//
// Parameters:
//   - values: the credentials to look for. Empty ones are skipped.
//
// Returns:
//   - []string: each leak, as the file and the value it holds.
//   - error: the failure to walk the sandbox or read a file.
func (sb *Sandbox) Leaks(values ...string) ([]string, error) {
	// The walk stays inside the sandbox root, whatever links gofi or a fake left in it.
	root, err := os.OpenRoot(sb.Root)
	if err != nil {
		return nil, fmt.Errorf("look for leaks: %w", err)
	}

	defer func() { _ = root.Close() }()

	var found []string

	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || !entry.Type().IsRegular() {
			return walkErr
		}

		data, readErr := root.ReadFile(name)
		if readErr != nil {
			return fmt.Errorf("read %s: %w", name, readErr)
		}

		for _, value := range values {
			if value != "" && bytes.Contains(data, []byte(value)) {
				found = append(found, filepath.Join(sb.Root, name)+" holds "+value)
			}
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("look for leaks: %w", err)
	}

	return found, nil
}

// checkLeaks looks for every credential of the fakes, and for extra, in the sandbox's files.
//
// Parameters:
//   - extra: more credentials, such as the secrets file's passphrase.
//
// Returns:
//   - error: [ErrLeak] naming each leak, or the failure to look.
func (sb *Sandbox) checkLeaks(extra ...string) error {
	found, err := sb.Leaks(append(slices.Clone(fakeCredentials), extra...)...)
	if err != nil {
		return err
	}

	if len(found) > 0 {
		return fmt.Errorf("%w: %s", ErrLeak, strings.Join(found, ", "))
	}

	return nil
}
