// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// deviceIDBytes is the size of a new device ID before hex encoding.
const deviceIDBytes = 16

// credentials reads a source's credential fields from the secrets store. The failure for a field
// missing from the store also matches [source.ErrSignIn], since a new sign-in stores the field
// again.
//
// Parameters:
//   - ctx: bounds the secrets calls.
//   - creds: the secrets store.
//   - acct: the source.
//
// Returns:
//   - map[string]secrets.Secret: the values by field name.
//   - error: [secrets.ErrNotFound] for a missing field (it matches [source.ErrSignIn]), or the
//     secrets failure.
func credentials(ctx context.Context, creds secrets.Store, acct *Account) (map[string]secrets.Secret, error) {
	values := make(map[string]secrets.Secret, len(acct.Fields))

	for _, field := range acct.Fields {
		value, err := creds.Get(ctx, secrets.Item(acct.ID, field))
		if errors.Is(err, secrets.ErrNotFound) {
			return nil, fmt.Errorf("read %s credential %s: %w: %w", acct.Name, field, source.ErrSignIn, err)
		}

		if err != nil {
			return nil, fmt.Errorf("read %s credential %s: %w", acct.Name, field, err)
		}

		values[field] = value
	}

	return values, nil
}

// NewDeviceID returns a random device ID, which a Jellyfin server ties its tokens to and plex.tv
// names gofi by among an account's devices.
//
// Returns:
//   - string: the ID.
//   - error: the random source failure.
func NewDeviceID() (string, error) {
	var raw [deviceIDBytes]byte

	_, err := rand.Read(raw[:])
	if err != nil {
		return "", fmt.Errorf("make device ID: %w", err)
	}

	return "gofi-" + hex.EncodeToString(raw[:]), nil
}

// storeCredentials stores a source's credential values in one write, which makes the secrets file
// seal itself once for them. It makes no call to the store for a source that keeps no credentials.
//
// Parameters:
//   - ctx: bounds the write.
//   - creds: the secrets store, which may be nil when fields is empty.
//   - id: the source's ID, which is part of each item's name.
//   - fields: the values by field name.
//
// Returns:
//   - error: the secrets failure.
func storeCredentials(ctx context.Context, creds secrets.Store, id int64, fields map[string]secrets.Secret) error {
	if len(fields) == 0 {
		return nil
	}

	return creds.Set(ctx, credentialItems(id, fields)) //nolint:wrapcheck // The caller wraps it once.
}

// credentialItems names a source's credential values by their secrets store items.
//
// Parameters:
//   - id: the source's ID, which is part of each item's name.
//   - fields: the values by field name.
//
// Returns:
//   - map[string]secrets.Secret: the values by item name, which is empty when fields is.
func credentialItems(id int64, fields map[string]secrets.Secret) map[string]secrets.Secret {
	items := make(map[string]secrets.Secret, len(fields))
	for field, value := range fields {
		items[secrets.Item(id, field)] = value
	}

	return items
}

// deleteCredentials deletes a source's credential fields in one write, which makes the secrets file
// seal itself once for them. It makes no call to the store for a source that keeps no credentials.
//
// Parameters:
//   - ctx: bounds the write.
//   - creds: the secrets store, which may be nil when fields is empty.
//   - id: the source's ID, which is part of each item's name.
//   - fields: the field names.
//
// Returns:
//   - error: the secrets failure.
func deleteCredentials(ctx context.Context, creds secrets.Store, id int64, fields []string) error {
	if len(fields) == 0 {
		return nil
	}

	items := make([]string, 0, len(fields))
	for _, field := range fields {
		items = append(items, secrets.Item(id, field))
	}

	return creds.Delete(ctx, items...) //nolint:wrapcheck // The caller wraps it once.
}
