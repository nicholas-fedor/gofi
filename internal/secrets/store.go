// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// Store keeps credentials.
type Store interface {
	// Get returns the item, or [ErrNotFound].
	Get(ctx context.Context, item string) (Secret, error)
	// Set stores the items, replacing any earlier values. It checks every name and value before
	// it stores any, and storing no items does nothing. The keyring keeps one entry per item,
	// and the secrets file takes them all in one write. A write that fails leaves every item as
	// it was, unless the store also fails to put one back, which the error then says.
	Set(ctx context.Context, items map[string]Secret) error
	// Delete removes the items. Removing a missing item is not an error, and removing no items
	// does nothing. The secrets file loses them all in one write.
	Delete(ctx context.Context, items ...string) error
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

// checkItems validates the names and value sizes of items, in name order.
//
// Parameters:
//   - items: the values by item name.
//
// Returns:
//   - error: [ErrBadItem] or [ErrTooLarge] for the first item that fails.
func checkItems(items map[string]Secret) error {
	for _, item := range slices.Sorted(maps.Keys(items)) {
		err := checkItem(item, items[item])
		if err != nil {
			return err
		}
	}

	return nil
}

// heldValues reads what each item holds before a write, so the write can be put back.
//
// Parameters:
//   - ctx: bounds the reads.
//   - store: the secrets store.
//   - items: the item names.
//
// Returns:
//   - map[string]Secret: the values by item name, with no entry for an item that holds none.
//   - error: the first read failure other than [ErrNotFound], naming the item.
func heldValues(ctx context.Context, store Store, items []string) (map[string]Secret, error) {
	held := make(map[string]Secret, len(items))

	for _, item := range items {
		value, err := store.Get(ctx, item)

		switch {
		case err == nil:
			held[item] = value
		case errors.Is(err, ErrNotFound):
		default:
			return nil, fmt.Errorf("read %s: %w", item, err)
		}
	}

	return held, nil
}

// checkNames validates item names.
//
// Parameters:
//   - items: the item names.
//
// Returns:
//   - error: [ErrBadItem] for the first name that fails.
func checkNames(items []string) error {
	for _, item := range items {
		err := checkItem(item, Secret{})
		if err != nil {
			return err
		}
	}

	return nil
}
