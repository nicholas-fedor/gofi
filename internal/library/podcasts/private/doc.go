// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package private has the rules of a private podcast feed.
//
// Its address has credentials in its user info, its query string, or its path. It recognizes such
// an address and gives the secrets store item for it. It also gives what a podcast's row keeps and
// what a failure shows.
//
// It seals the rows that still have such an address in them. It moves each address to the secrets
// store and rewrites the rows with SQLite's secure_delete on, which removes the old values from the
// database file.
package private
