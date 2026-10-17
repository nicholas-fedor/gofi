// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"errors"
	"fmt"
	"regexp"
)

// Store keeps credentials.
type Store interface {
	// Get returns the item, or [ErrNotFound].
	Get(ctx context.Context, item string) (Secret, error)
	// Set stores the item, replacing any earlier value.
	Set(ctx context.Context, item string, value Secret) error
	// Delete removes the item. Removing a missing item is not an error.
	Delete(ctx context.Context, item string) error
	// Check reports whether the store can be used now, or [ErrUnavailable].
	Check(ctx context.Context) error
}

// Backend names.
const (
	// BackendKeyring is the OS keyring.
	BackendKeyring = "keyring"
	// BackendFile is the age-encrypted secrets file.
	BackendFile = "file"
)

// maxValue is the largest value one item holds. Windows Credential Manager allows 2,560 bytes,
// the smallest limit of the supported keyrings.
const maxValue = 2560

var (
	// ErrNotFound is returned for an item the store does not hold.
	ErrNotFound = errors.New("secret not found")
	// ErrUnavailable is returned when the store cannot be reached, such as a keyring with no
	// session bus or a locked keychain.
	ErrUnavailable = errors.New("secret store unavailable")
	// ErrBadItem is returned for an item name outside the allowed form.
	ErrBadItem = errors.New("bad secret item name")
	// ErrTooLarge is returned for a value larger than one item may hold.
	ErrTooLarge = errors.New("secret too large")
	// ErrNotOpen is returned when the store was not opened as gofi started and cannot be opened
	// while the TUI runs, so no credential can be stored or deleted.
	ErrNotOpen = errors.New("the secrets store is not open")
)

// itemName is the form of an item name: lowercase words, digits and dashes, separated by slashes.
var itemName = regexp.MustCompile(`^[a-z0-9-]+(/[a-z0-9-]+)*$`)

// Item names one credential field of a source, such as "source/3/token".
//
// Parameters:
//   - sourceID: the source's ID.
//   - field: the credential field.
//
// Returns:
//   - string: the item name.
func Item(sourceID int64, field string) string {
	return fmt.Sprintf("source/%d/%s", sourceID, field)
}

// checkItem validates an item name and value size.
//
// Parameters:
//   - item: the item name.
//   - value: the value, or the zero Secret when only the name matters.
//
// Returns:
//   - error: [ErrBadItem] or [ErrTooLarge].
func checkItem(item string, value Secret) error {
	if !itemName.MatchString(item) {
		return fmt.Errorf("%w: %q", ErrBadItem, item)
	}

	if len(value.Reveal()) > maxValue {
		return fmt.Errorf("%w: %s holds %d bytes, the limit is %d", ErrTooLarge, item, len(value.Reveal()), maxValue)
	}

	return nil
}
