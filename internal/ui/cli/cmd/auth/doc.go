// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package auth holds the auth command, which chooses where credentials are stored: the OS
// keyring or an encrypted file. It also reports whether that store can be used without unlocking
// it.
package auth
