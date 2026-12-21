// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package storetest leaves databases as an older gofi left them.
//
// It serves the tests of what opens a database whose schema is one migration behind, such as after
// an upgrade. It also tells which file a database is in, for tests that read the file itself.
package storetest
