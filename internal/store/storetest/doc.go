// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package storetest creates the databases tests start from.
//
// A database has the latest schema, or is one migration behind, such as after an upgrade. The
// package also tells which file a database is in, for tests that read the file itself.
package storetest
