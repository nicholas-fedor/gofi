// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tables holds the rule for which packages query each table of gofi's database.
//
// Its tests list the owners of every table and read the source of every package under internal for
// a query from anywhere else. They stand apart from the store's own tests. These tests read no
// source, so a change elsewhere in gofi leaves the store's results as they were.
package tables
