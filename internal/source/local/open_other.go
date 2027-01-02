// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !unix

package local

// openNoWait is no flag where opening a file never waits on a writer.
const openNoWait = 0
