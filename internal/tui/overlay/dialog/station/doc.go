// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package station holds the dialogs of an internet radio station: Add station and Edit station,
// which it declares for the account dialog to run, and the dialog that asks before a station is
// removed. Their calls run outside the update loop
// through the adder, the editor and the remover the TUI hands them. The station added, saved or
// removed comes back as an [AddedMsg], a [SavedMsg] or a [RemovedMsg]. The TUI takes these in
// whether the dialog still shows or not. Edit station's Remove asks for the remove dialog with a
// [RemoveAskMsg].
package station
