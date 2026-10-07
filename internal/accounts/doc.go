// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package accounts keeps the remote sources the user added, such as a Navidrome server. The
// database holds what identifies each one. Its credentials go to the secrets store, one item
// per field, and are removed with it.
package accounts
