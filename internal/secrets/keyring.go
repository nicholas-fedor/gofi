// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/nicholas-fedor/gofi/internal/build"
)

// Keyring keeps credentials in the OS keyring: Secret Service on Linux, the Keychain on macOS
// and Credential Manager on Windows.
type Keyring struct {
	// os is the keyring the calls go to.
	os Provider
	// timeout bounds each call, since an unlock prompt can wait forever.
	timeout time.Duration
}

// Provider is the OS keyring interface the store calls.
type Provider interface {
	Get(service, user string) (string, error)
	Set(service, user, password string) error
	Delete(service, user string) error
}

// osKeyring calls the OS keyring through go-keyring.
type osKeyring struct{}

// Keyring constants.
const (
	// service names gofi's entries in the keyring.
	service = build.Name
	// probeItem is read by Check. It is never written, so reading it finds nothing.
	probeItem = "probe"
	// DefaultTimeout bounds each keyring call.
	DefaultTimeout = 10 * time.Second
)

var (
	_ Store    = (*Keyring)(nil)
	_ Provider = osKeyring{}
)

// NewKeyring returns a store in the OS keyring.
//
// Parameters:
//   - timeout: bounds each call, or 0 for [DefaultTimeout].
//
// Returns:
//   - *Keyring: the store.
func NewKeyring(timeout time.Duration) *Keyring {
	return keyringWith(osKeyring{}, timeout)
}

// Check reads an item that is never written, to learn whether the keyring answers.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: [ErrUnavailable] when the keyring cannot be reached.
func (k *Keyring) Check(ctx context.Context) error {
	_, err := k.Get(ctx, probeItem)
	if errors.Is(err, ErrNotFound) {
		return nil
	}

	return err
}

// Delete removes items, one keyring call each, and stops at the first that fails. Removing a
// missing item is not an error.
//
// Parameters:
//   - ctx: bounds the calls.
//   - items: the item names.
//
// Returns:
//   - error: [ErrBadItem], or [ErrUnavailable] or the keyring failure naming the item.
func (k *Keyring) Delete(ctx context.Context, items ...string) error {
	err := checkNames(items)
	if err != nil {
		return err
	}

	for _, item := range items {
		err = k.call(ctx, func() error { return k.os.Delete(service, item) })
		if err != nil && !errors.Is(err, ErrNotFound) {
			return fmt.Errorf("delete %s: %w", item, err)
		}
	}

	return nil
}

// Get returns an item.
//
// Parameters:
//   - ctx: bounds the call.
//   - item: the item name.
//
// Returns:
//   - Secret: the value.
//   - error: [ErrNotFound], [ErrBadItem], [ErrUnavailable] or the keyring failure.
func (k *Keyring) Get(ctx context.Context, item string) (Secret, error) {
	err := checkItem(item, Secret{})
	if err != nil {
		return Secret{}, err
	}

	var value string

	err = k.call(ctx, func() error {
		var getErr error

		value, getErr = k.os.Get(service, item)

		return getErr //nolint:wrapcheck // call maps the error.
	})
	if err != nil {
		return Secret{}, err
	}

	return New(value), nil
}

// Set stores items in name order, one keyring entry each, since each OS keyring limits the size
// of an entry and has no write of several. It first reads what each item holds. When a write
// fails, Set puts back each item it wrote: an item that held a value gets it again, and an item
// that held none is removed. A cancel of ctx does not stop that, so a canceled write leaves no
// part of itself behind either. Only a keyring that also fails the put back keeps part.
//
// Parameters:
//   - ctx: bounds the calls.
//   - items: the credentials by item name.
//
// Returns:
//   - error: [ErrBadItem], [ErrTooLarge], or [ErrUnavailable] or the keyring failure naming the
//     item, joined with any failure to put an item back.
func (k *Keyring) Set(ctx context.Context, items map[string]Secret) error {
	err := checkItems(items)
	if err != nil {
		return err
	}

	names := slices.Sorted(maps.Keys(items))
	earlier := make(map[string]Secret, len(names))

	for _, item := range names {
		value, getErr := k.Get(ctx, item)

		switch {
		case getErr == nil:
			earlier[item] = value
		case errors.Is(getErr, ErrNotFound):
		default:
			return fmt.Errorf("read %s: %w", item, getErr)
		}
	}

	for i, item := range names {
		err = k.call(ctx, func() error { return k.os.Set(service, item, items[item].Reveal()) })
		if err != nil {
			// The failed write is put back too, since a keyring can store an entry and still fail.
			return errors.Join(fmt.Errorf("store %s: %w", item, err),
				k.restore(context.WithoutCancel(ctx), names[:i+1], earlier))
		}
	}

	return nil
}

// call runs one keyring call within the timeout and maps its error.
//
// Parameters:
//   - ctx: bounds the call.
//   - fn: the call.
//
// Returns:
//   - error: [ErrNotFound], [ErrTooLarge], or [ErrUnavailable] wrapping the cause.
func (k *Keyring) call(ctx context.Context, fn func() error) error {
	ctx, cancel := context.WithTimeout(ctx, k.timeout)
	defer cancel()

	// The OS call cannot be canceled. The one-slot channel lets it finish and exit on its own
	// after a timeout, with its result dropped.
	done := make(chan error, 1)

	go func() { done <- fn() }()

	select {
	case err := <-done:
		return keyringError(err)
	case <-ctx.Done():
		return fmt.Errorf("%w: keyring did not answer: %w", ErrUnavailable, context.Cause(ctx))
	}
}

// restore puts items back as they were before a write: an item with an earlier value gets it
// again, and an item without one is removed.
//
// Parameters:
//   - ctx: bounds the calls.
//   - items: the items the write reached.
//   - earlier: the values the items held before, by item name.
//
// Returns:
//   - error: each failure to put an item back, naming the item, joined.
func (k *Keyring) restore(ctx context.Context, items []string, earlier map[string]Secret) error {
	var errs []error

	for _, item := range items {
		value, held := earlier[item]

		err := k.call(ctx, func() error {
			if held {
				return k.os.Set(service, item, value.Reveal())
			}

			return k.os.Delete(service, item)
		})
		if err != nil && !errors.Is(err, ErrNotFound) {
			errs = append(errs, fmt.Errorf("put back %s: %w", item, err))
		}
	}

	return errors.Join(errs...)
}

// Delete removes an entry from the OS keyring.
//
// Parameters:
//   - svc: the service name.
//   - user: the entry name.
//
// Returns:
//   - error: the keyring failure.
func (osKeyring) Delete(svc, user string) error {
	return keyring.Delete(svc, user) //nolint:wrapcheck // keyringError maps the error.
}

// Get reads an entry from the OS keyring.
//
// Parameters:
//   - svc: the service name.
//   - user: the entry name.
//
// Returns:
//   - string: the value.
//   - error: the keyring failure.
func (osKeyring) Get(svc, user string) (string, error) {
	return keyring.Get(svc, user) //nolint:wrapcheck // keyringError maps the error.
}

// Set writes an entry to the OS keyring.
//
// Parameters:
//   - svc: the service name.
//   - user: the entry name.
//   - password: the value.
//
// Returns:
//   - error: the keyring failure.
func (osKeyring) Set(svc, user, password string) error {
	return keyring.Set(svc, user, password) //nolint:wrapcheck // keyringError maps the error.
}

// keyringWith returns a store that calls provider.
//
// Parameters:
//   - provider: the keyring to call.
//   - timeout: bounds each call, or 0 for [DefaultTimeout].
//
// Returns:
//   - *Keyring: the store.
func keyringWith(provider Provider, timeout time.Duration) *Keyring {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	return &Keyring{os: provider, timeout: timeout}
}

// keyringError maps a go-keyring error to the package errors.
//
// Parameters:
//   - err: the go-keyring error, or nil.
//
// Returns:
//   - error: nil, [ErrNotFound], [ErrTooLarge], or [ErrUnavailable] wrapping err.
func keyringError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, keyring.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, keyring.ErrSetDataTooBig):
		return ErrTooLarge
	default:
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
}
