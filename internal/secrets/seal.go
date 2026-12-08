// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"

	"filippo.io/age"
)

// unseal decrypts and decodes the secrets file. It returns the memory the key derivation took,
// 256 MiB at age's default work factor, to the system before it returns.
//
// Parameters:
//   - sealed: the encrypted file.
//   - passphrase: the passphrase.
//
// Returns:
//   - map[string]string: the items.
//   - error: [ErrEmptyPassphrase], the failure of a wrong passphrase, or the decrypt or decode
//     failure.
func unseal(sealed []byte, passphrase Secret) (map[string]string, error) {
	if passphrase.Empty() {
		return nil, ErrEmptyPassphrase
	}

	// The derivation's buffer is garbage once the key is made, right or wrong. An idle gofi
	// collects none for minutes, and until then it lets its other garbage grow against a heap
	// that large.
	defer debug.FreeOSMemory()

	identity, err := age.NewScryptIdentity(passphrase.Reveal())
	if err != nil {
		return nil, fmt.Errorf("unlock secrets file: %w", err)
	}

	plain, err := age.Decrypt(bytes.NewReader(sealed), identity)

	var noMatch *age.NoIdentityMatchError

	switch {
	case errors.As(err, &noMatch), errors.Is(err, age.ErrIncorrectIdentity):
		return nil, errWrongPassphrase
	case err != nil:
		return nil, fmt.Errorf("unlock secrets file: %w", err)
	default:
		// Unlocked.
	}

	raw, err := io.ReadAll(plain)
	if err != nil {
		return nil, fmt.Errorf("decrypt secrets file: %w", err)
	}

	items := map[string]string{}

	err = json.Unmarshal(raw, &items)
	if err != nil {
		return nil, fmt.Errorf("decode secrets file: %w", err)
	}

	return items, nil
}

// seal encodes and encrypts the items. It returns the memory the key derivation took to the
// system before it returns, as unsealing the file does.
//
// Parameters:
//   - items: the items.
//   - passphrase: the passphrase.
//   - workFactor: the scrypt work factor, or 0 for age's default.
//
// Returns:
//   - []byte: the encrypted file.
//   - error: [ErrEmptyPassphrase], or the encrypt failure.
func seal(items map[string]string, passphrase Secret, workFactor int) ([]byte, error) {
	if passphrase.Empty() {
		return nil, ErrEmptyPassphrase
	}

	defer debug.FreeOSMemory()

	recipient, err := age.NewScryptRecipient(passphrase.Reveal())
	if err != nil {
		return nil, fmt.Errorf("lock secrets file: %w", err)
	}

	if workFactor > 0 {
		recipient.SetWorkFactor(workFactor)
	}

	// A map of strings always encodes.
	raw, _ := json.Marshal(items)

	var sealed bytes.Buffer

	writer, err := age.Encrypt(&sealed, recipient)
	if err != nil {
		return nil, fmt.Errorf("lock secrets file: %w", err)
	}

	_, err = writer.Write(raw)
	if err != nil {
		return nil, fmt.Errorf("encrypt secrets file: %w", err)
	}

	err = writer.Close()
	if err != nil {
		return nil, fmt.Errorf("encrypt secrets file: %w", err)
	}

	return sealed.Bytes(), nil
}

// replaceFile writes the data to a private temporary file next to the file and renames it over
// the file. A crash leaves either the old file or the new one.
//
// Parameters:
//   - path: the file to replace.
//   - data: the new contents.
//
// Returns:
//   - error: the write failure.
func replaceFile(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("write secrets file: %w", err)
	}

	tempPath := temp.Name()

	// CreateTemp makes the file 0600 already. The mode is set again in case the umask changed it.
	err = errors.Join(temp.Chmod(fileMode), write(temp, data), temp.Sync(), temp.Close())
	if err != nil {
		return errors.Join(fmt.Errorf("write secrets file: %w", err), os.Remove(tempPath))
	}

	err = os.Rename(tempPath, path)
	if err != nil {
		return errors.Join(fmt.Errorf("replace secrets file: %w", err), os.Remove(tempPath))
	}

	return nil
}

// write writes the whole of the data to the writer.
//
// Parameters:
//   - w: the writer.
//   - data: the bytes to write.
//
// Returns:
//   - error: the write failure.
func write(w io.Writer, data []byte) error {
	_, err := w.Write(data)
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}

	return nil
}
