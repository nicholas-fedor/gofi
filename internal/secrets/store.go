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
	// Set stores the items.
	//
	// It replaces any earlier values. It checks every name and value before it stores any, and
	// storing no items does nothing. The keyring keeps one entry per item, and the secrets file
	// takes them all in one write.
	//
	// A write that fails leaves every item as it was, unless the store also fails to put one back,
	// which the error then says.
	Set(ctx context.Context, items map[string]Secret) error
	// Delete removes the items, for the secrets file in one write. Removing a missing item is not
	// an error, and removing no items does nothing.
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

// maxValue is the largest value one item holds. Windows Credential Manager allows 2,560 bytes, the
// smallest limit of the supported keyrings.
const maxValue = 2560

var (
	// ErrNotFound is returned for an item that is not in the store.
	ErrNotFound = errors.New("secret not found")
	// ErrUnavailable is returned when the store cannot be reached, such as a keyring with no
	// session bus or a locked keychain.
	ErrUnavailable = errors.New("secret store unavailable")
	// errBadItem is returned for an item name outside the allowed form.
	errBadItem = errors.New("bad secret item name")
	// errTooLarge is returned for a value larger than one item may hold.
	errTooLarge = errors.New("secret too large")
	// ErrNotOpen is returned when the store was not opened as gofi started and cannot be opened
	// while the TUI runs, so no credential can be stored or deleted.
	ErrNotOpen = errors.New("the secrets store is not open")
)

// itemName is the form of an item name: lowercase words, digits, and dashes, separated by slashes.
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
//   - error: a bad item name or a value too large for one item.
func checkItem(item string, value Secret) error {
	if !itemName.MatchString(item) {
		return fmt.Errorf("%w: %q", errBadItem, item)
	}

	if len(value.Reveal()) > maxValue {
		return fmt.Errorf("%w: %s holds %d bytes, the limit is %d", errTooLarge, item, len(value.Reveal()), maxValue)
	}

	return nil
}

// checkItems validates the names and value sizes of items, in name order.
//
// Parameters:
//   - items: the values by item name.
//
// Returns:
//   - error: a bad item name or a value too large for one item, for the first item that fails.
func checkItems(items map[string]Secret) error {
	for _, item := range slices.Sorted(maps.Keys(items)) {
		err := checkItem(item, items[item])
		if err != nil {
			return err
		}
	}

	return nil
}

// heldValues reads the value of each item before a write, so that the write can be put back.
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
//   - error: a bad item name for the first name that fails.
func checkNames(items []string) error {
	for _, item := range items {
		err := checkItem(item, Secret{})
		if err != nil {
			return err
		}
	}

	return nil
}

// Replace stores items and then runs commit, such as the database write that records them.
//
// When the commit fails, Replace puts every item back as it was before. An item that had a value
// gets it again, and an item that had none is removed. The store and what the commit writes agree
// either way.
//
// A cancel of ctx does not stop the put back. With no items, Replace runs commit alone and never
// calls store, which may then be nil.
//
// Parameters:
//   - ctx: bounds the store's calls and commit.
//   - store: the secrets store.
//   - items: the credentials by item name.
//   - commit: the write the items belong with, run once they are stored.
//
// Returns:
//   - error: the store's failure or the commit failure joined with any failure to put the items
//     back, where a store failure runs no commit and leaves every item as it was.
func Replace(ctx context.Context, store Store, items map[string]Secret, commit func(ctx context.Context) error) error {
	if len(items) == 0 {
		return commit(ctx)
	}

	names := slices.Sorted(maps.Keys(items))

	earlier, err := heldValues(ctx, store, names)
	if err != nil {
		return err
	}

	err = store.Set(ctx, items)
	if err != nil {
		return err //nolint:wrapcheck // The caller wraps it once.
	}

	err = commit(ctx)
	if err == nil {
		return nil
	}

	// A commit that fails because ctx ended still has its items put back.
	restore := context.WithoutCancel(ctx)
	unheld := slices.DeleteFunc(names, func(item string) bool {
		_, held := earlier[item]

		return held
	})

	putBack := errors.Join(store.Set(restore, earlier), store.Delete(restore, unheld...))
	if putBack != nil {
		return errors.Join(err, fmt.Errorf("put back: %w", putBack))
	}

	return err
}
