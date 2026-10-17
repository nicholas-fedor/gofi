// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// deviceIDBytes is the size of a new device ID before hex encoding.
const deviceIDBytes = 16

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
