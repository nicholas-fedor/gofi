// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package private keeps the rules of a private podcast feed, whose address carries credentials
// in its user info, its query string or its path. It tells such an address, names the secrets
// store item that keeps it in full, and gives what a podcast's row keeps and what a failure shows
// of it. It seals the rows that still hold such an address. It moves each address to the secrets
// store and rewrites the rows with SQLite's secure_delete on, so the old values leave the
// database file.
package private
