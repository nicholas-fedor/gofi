// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package library is the Library section of the Settings view.
//
// It lists the music folders, each with whether it is watched, checked every so many minutes, or
// missing. From the caller it requests the Add folder dialog, a rescan, and the question before a
// folder is removed.
//
// Below the folders are the watch of the folders, the checks of the folders gofi cannot watch and
// whether a search includes the folders.
package library
