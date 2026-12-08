// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"sync"
)

// File keeps credentials in an age file encrypted with a passphrase. The passphrase is asked for
// once, on first use. The decrypted items stay in memory for the life of the process.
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
	// ErrFileExists is returned when the secrets file already exists.
	ErrFileExists = errors.New("secrets file already exists")
	// errWrongPassphrase is returned when the passphrase does not unlock the file.
	errWrongPassphrase = errors.New("wrong passphrase")
	// ErrEmptyPassphrase is returned for an empty passphrase.
	ErrEmptyPassphrase = errors.New("empty passphrase")
	// ErrLocked is returned when the secrets file cannot be opened while the TUI runs, since its
	// passphrase cannot be asked for on the terminal the TUI is using.
	ErrLocked = errors.New("the secrets file is locked")
)

var _ Store = (*File)(nil)

// newFile returns a store in the age file at path.
//
// Parameters:
//   - path: the secrets file.
//   - ask: asks for the passphrase on first use.
//   - opts: the scrypt work factor for writing.
//
// Returns:
//   - *File: the store, still locked.
func newFile(path string, ask Prompter, opts FileOptions) *File {
	return &File{ask: ask, items: nil, path: path, passphrase: Secret{}, mu: sync.Mutex{}, workFactor: opts.WorkFactor}
}

// createFile writes an empty secrets file encrypted with passphrase.
//
// Parameters:
//   - path: the secrets file. Its directory must exist.
//   - passphrase: the passphrase.
//   - opts: the scrypt work factor.
//
// Returns:
//   - error: [ErrFileExists], [ErrEmptyPassphrase], or the write failure.
func createFile(path string, passphrase Secret, opts FileOptions) error {
	_, err := os.Lstat(path)
	if err == nil {
		return fmt.Errorf("%w: %s", ErrFileExists, path)
	}

	store := &File{
		ask: nil, items: nil, path: path, passphrase: passphrase, mu: sync.Mutex{}, workFactor: opts.WorkFactor,
	}

	return store.save(map[string]string{})
}

// Check unlocks the file, asking for the passphrase if it is not known yet.
//
// Parameters:
//   - ctx: bounds asking for the passphrase.
//
// Returns:
//   - error: [ErrNoFile], the failure of a wrong passphrase, or the read failure.
func (f *File) Check(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.load(ctx)
}

// Delete removes items, sealing the file once per call. Removing a missing item is not an error.
// When the file holds none of the items, or none are given, it is left as it is.
//
// Parameters:
//   - ctx: bounds asking for the passphrase.
//   - items: the item names.
//
// Returns:
//   - error: a bad item name, the unlock failure, or the write failure.
func (f *File) Delete(ctx context.Context, items ...string) error {
	err := checkNames(items)
	if err != nil || len(items) == 0 {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	err = f.load(ctx)
	if err != nil {
		return err
	}

	next := maps.Clone(f.items)
	for _, item := range items {
		delete(next, item)
	}

	if len(next) == len(f.items) {
		return nil
	}

	return f.save(next)
}

// Get returns an item.
//
// Parameters:
//   - ctx: bounds asking for the passphrase.
//   - item: the item name.
//
// Returns:
//   - Secret: the value.
//   - error: [ErrNotFound], a bad item name, or the unlock failure.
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

// Set stores items, sealing the file once per call, since each seal runs scrypt. A write that
// fails leaves the file and the store as they were. Storing no items leaves the file as it is.
//
// Parameters:
//   - ctx: bounds asking for the passphrase.
//   - items: the credentials by item name.
//
// Returns:
//   - error: a bad item name, a value too large for one item, the unlock failure, or the write failure.
func (f *File) Set(ctx context.Context, items map[string]Secret) error {
	err := checkItems(items)
	if err != nil || len(items) == 0 {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	err = f.load(ctx)
	if err != nil {
		return err
	}

	next := maps.Clone(f.items)
	for item, value := range items {
		next[item] = value.Reveal()
	}

	return f.save(next)
}

// load decrypts the file into memory unless that already happened. The caller holds mu.
//
// Parameters:
//   - ctx: bounds asking for the passphrase.
//
// Returns:
//   - error: [ErrNoFile], [ErrEmptyPassphrase], the failure of a wrong passphrase, or the read
//     failure.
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

// save encrypts items and replaces the file with them. The store takes the items only after the
// file is written. A failed write leaves both as they were. The caller holds mu.
//
// Parameters:
//   - items: every item the file is to contain.
//
// Returns:
//   - error: [ErrEmptyPassphrase], or the encrypt or write failure.
func (f *File) save(items map[string]string) error {
	sealed, err := seal(items, f.passphrase, f.workFactor)
	if err != nil {
		return err
	}

	err = replaceFile(f.path, sealed)
	if err != nil {
		return err
	}

	f.items = items

	return nil
}
