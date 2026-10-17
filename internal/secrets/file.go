// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"filippo.io/age"
)

// File keeps credentials in an age file encrypted with a passphrase. The passphrase is asked
// for once, on first use, and the decrypted items stay in memory for the life of the process.
type File struct {
	// ask returns the passphrase.
	ask Prompter
	// items holds the decrypted items once loaded, or nil before.
	items map[string]string
	// passphrase unlocks and re-encrypts the file once known.
	passphrase Secret
	// path is the secrets file.
	path string
	// workFactor is the scrypt work factor for writing, or 0 for age's default.
	workFactor int
	// mu guards items and passphrase.
	mu sync.Mutex
}

// Prompter asks the user for the passphrase of the secrets file.
type Prompter func(ctx context.Context) (Secret, error)

// FileOptions tunes a [File].
type FileOptions struct {
	// WorkFactor is the scrypt work factor, as a power of two, or 0 for age's default.
	WorkFactor int
}

// fileMode keeps the secrets file private to the owner.
const fileMode = 0o600

var (
	// ErrNoFile is returned when the secrets file does not exist yet.
	ErrNoFile = errors.New("no secrets file (run gofi auth init --backend file)")
	// ErrFileExists is returned by [CreateFile] when the secrets file already exists.
	ErrFileExists = errors.New("secrets file already exists")
	// ErrWrongPassphrase is returned when the passphrase does not unlock the file.
	ErrWrongPassphrase = errors.New("wrong passphrase")
	// ErrEmptyPassphrase is returned for an empty passphrase.
	ErrEmptyPassphrase = errors.New("empty passphrase")
	// ErrLocked is returned when the secrets file cannot be opened while the TUI runs, since its
	// passphrase cannot be asked for on the terminal the TUI holds.
	ErrLocked = errors.New("the secrets file is locked")
)

var _ Store = (*File)(nil)

// NewFile returns a store in the age file at path.
//
// Parameters:
//   - path: the secrets file.
//   - ask: asks for the passphrase on first use.
//   - opts: the scrypt work factor for writing.
//
// Returns:
//   - *File: the store, still locked.
func NewFile(path string, ask Prompter, opts FileOptions) *File {
	return &File{ask: ask, items: nil, path: path, passphrase: Secret{}, mu: sync.Mutex{}, workFactor: opts.WorkFactor}
}

// CreateFile writes an empty secrets file encrypted with passphrase.
//
// Parameters:
//   - path: the secrets file. Its directory must exist.
//   - passphrase: the passphrase.
//   - opts: the scrypt work factor.
//
// Returns:
//   - error: [ErrFileExists], [ErrEmptyPassphrase], or the write failure.
func CreateFile(path string, passphrase Secret, opts FileOptions) error {
	_, err := os.Lstat(path)
	if err == nil {
		return fmt.Errorf("%w: %s", ErrFileExists, path)
	}

	store := &File{
		ask: nil, items: map[string]string{}, path: path, passphrase: passphrase, mu: sync.Mutex{},
		workFactor: opts.WorkFactor,
	}

	return store.save()
}

// Check unlocks the file, asking for the passphrase if it is not known yet.
//
// Parameters:
//   - ctx: bounds asking for the passphrase.
//
// Returns:
//   - error: [ErrNoFile], [ErrWrongPassphrase], or the read failure.
func (f *File) Check(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.load(ctx)
}

// Delete removes an item. Removing a missing item is not an error.
//
// Parameters:
//   - ctx: bounds asking for the passphrase.
//   - item: the item name.
//
// Returns:
//   - error: [ErrBadItem], the unlock failure, or the write failure.
func (f *File) Delete(ctx context.Context, item string) error {
	err := checkItem(item, Secret{})
	if err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	err = f.load(ctx)
	if err != nil {
		return err
	}

	if _, ok := f.items[item]; !ok {
		return nil
	}

	delete(f.items, item)

	return f.save()
}

// Get returns an item.
//
// Parameters:
//   - ctx: bounds asking for the passphrase.
//   - item: the item name.
//
// Returns:
//   - Secret: the value.
//   - error: [ErrNotFound], [ErrBadItem], or the unlock failure.
func (f *File) Get(ctx context.Context, item string) (Secret, error) {
	err := checkItem(item, Secret{})
	if err != nil {
		return Secret{}, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	err = f.load(ctx)
	if err != nil {
		return Secret{}, err
	}

	value, ok := f.items[item]
	if !ok {
		return Secret{}, ErrNotFound
	}

	return New(value), nil
}

// Set stores an item.
//
// Parameters:
//   - ctx: bounds asking for the passphrase.
//   - item: the item name.
//   - value: the credential.
//
// Returns:
//   - error: [ErrBadItem], [ErrTooLarge], the unlock failure, or the write failure.
func (f *File) Set(ctx context.Context, item string, value Secret) error {
	err := checkItem(item, value)
	if err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	err = f.load(ctx)
	if err != nil {
		return err
	}

	f.items[item] = value.Reveal()

	return f.save()
}

// load decrypts the file into memory unless that already happened. The caller holds mu.
//
// Parameters:
//   - ctx: bounds asking for the passphrase.
//
// Returns:
//   - error: [ErrNoFile], [ErrEmptyPassphrase], [ErrWrongPassphrase], or the read failure.
func (f *File) load(ctx context.Context) error {
	if f.items != nil {
		return nil
	}

	sealed, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNoFile
	}

	if err != nil {
		return fmt.Errorf("read secrets file: %w", err)
	}

	passphrase, err := f.ask(ctx)
	if err != nil {
		return fmt.Errorf("ask for passphrase: %w", err)
	}

	items, err := unseal(sealed, passphrase)
	if err != nil {
		return err
	}

	f.items, f.passphrase = items, passphrase

	return nil
}

// save encrypts the items and replaces the file with them. The caller holds mu.
//
// Returns:
//   - error: [ErrEmptyPassphrase], or the encrypt or write failure.
func (f *File) save() error {
	sealed, err := seal(f.items, f.passphrase, f.workFactor)
	if err != nil {
		return err
	}

	return replaceFile(f.path, sealed)
}

// unseal decrypts and decodes the secrets file.
//
// Parameters:
//   - sealed: the encrypted file.
//   - passphrase: the passphrase.
//
// Returns:
//   - map[string]string: the items.
//   - error: [ErrEmptyPassphrase], [ErrWrongPassphrase], or the decrypt or decode failure.
func unseal(sealed []byte, passphrase Secret) (map[string]string, error) {
	if passphrase.Empty() {
		return nil, ErrEmptyPassphrase
	}

	identity, err := age.NewScryptIdentity(passphrase.Reveal())
	if err != nil {
		return nil, fmt.Errorf("unlock secrets file: %w", err)
	}

	plain, err := age.Decrypt(bytes.NewReader(sealed), identity)

	var noMatch *age.NoIdentityMatchError

	switch {
	case errors.As(err, &noMatch), errors.Is(err, age.ErrIncorrectIdentity):
		return nil, ErrWrongPassphrase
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

// seal encodes and encrypts the items.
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

// replaceFile writes data to a private temporary file next to path and renames it over path, so
// a crash leaves either the old file or the new one.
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

	// CreateTemp makes the file 0600 already. Chmod keeps that true whatever the umask did.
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

// write writes all of data to w.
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
