// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package process

// undumpable does nothing where the OS offers no way for a process to refuse being traced.
func undumpable() {}
