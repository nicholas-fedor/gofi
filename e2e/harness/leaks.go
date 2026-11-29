// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
)

// minCredential is the shortest credential the scan tells apart from other text. A shorter one
// such as "e2e" occurs in a sandbox's paths and in the fakes' own answers, which gofi keeps.
const minCredential = 10

// fakeCredentials are the credentials the fakes under e2e/fake accept
// or hand out, and the prefixes of the tokens they number. gofi keeps them only in the encrypted
// secrets file. So none may reach any other file of a sandbox in plaintext, the log and the
// database among them.
var fakeCredentials = []string{
	subsonictest.Password, jellyfintest.Password, jellyfintest.Secret, jellyfintest.Token,
	lastfmtest.Key, lastfmtest.Secret, lastfmtest.Session,
	"account-token-", "server-token-", "transient-",
}

// Errors of the leak scan.
var (
	// errLeak is returned by [terminal.Term.Close] when a credential reached a file in the sandbox.
	errLeak = errors.New("a credential reached a file in the sandbox")
	// errAmbiguousCredential is returned by [Sandbox.Leaks] for a credential the scan cannot tell
	// apart from text that is no credential.
	//
	// That is one shorter than 10 bytes, or one the sandbox's own path holds, which gofi writes into
	// its database and log.
	errAmbiguousCredential = errors.New("a credential the leak scan looks for is not unique")
)

// Leaks lists the files in the sandbox that hold one of values in plaintext.
//
// Its log, database and caches are among those files. A value that could match text that is no
// credential is refused before the scan, so a match always means a leak.
//
// Parameters:
//   - values: the credentials to look for. Empty ones are skipped.
//
// Returns:
//   - []string: each leak, as the file and the value it holds.
//   - error: a refusal of an ambiguous credential, or the failure to walk the sandbox or read a file.
func (sb *Sandbox) Leaks(values ...string) ([]string, error) {
	err := sb.checkUnique(values)
	if err != nil {
		return nil, err
	}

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

// checkLeaks looks in the sandbox's files for every credential of the fakes and for extra.
//
// Parameters:
//   - extra: more credentials, such as the secrets file's passphrase.
//
// Returns:
//   - error: a leak failure naming each leak, or the failure to look.
func (sb *Sandbox) checkLeaks(extra ...string) error {
	found, err := sb.Leaks(append(slices.Clone(fakeCredentials), extra...)...)
	if err != nil {
		return err
	}

	if len(found) > 0 {
		return fmt.Errorf("%w: %s", errLeak, strings.Join(found, ", "))
	}

	return nil
}

// checkUnique refuses a credential the leak scan cannot tell apart from text that is no
// credential: one shorter than 10 bytes, or one the sandbox's path holds.
//
// Parameters:
//   - values: the credentials. Empty ones are skipped.
//
// Returns:
//   - error: a refusal of an ambiguous credential naming the first such credential, or nil.
func (sb *Sandbox) checkUnique(values []string) error {
	for _, value := range values {
		if value != "" && (len(value) < minCredential || strings.Contains(sb.Root, value)) {
			return fmt.Errorf("look for leaks: %w: %q", errAmbiguousCredential, value)
		}
	}

	return nil
}
