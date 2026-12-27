# TUI

## Design

- The layout, breakpoints, and copy follow the boards in `design/`. [design/README.md](../../design/README.md) describes them.
- Change the board in Penpot first, then export `design/`, then change the code.
- Take every color from the theme tokens.
- Write short copy without explanations.

## Views and Dialogs

- A view is a package in `panel/<screen>`. A dialog is a package in `overlay/dialog/<dialog>`.
- A view imports no other view except its own sub-screens. It opens a dialog through `foundations/ask`.
- A dialog imports no other dialog except `confirm`, `signin`, and `status`. The account dialog also imports its own steps, and `lastfm`, `listenbrainz`, and `station` import the account dialog.
- Only `panel/tablist` imports the views. Only `overlay/dialog/specs` imports the dialogs.

Views and dialogs use these file names.

| File         | View                                   | Dialog                                 |
|--------------|----------------------------------------|----------------------------------------|
| `model.go`   | State, `New`, and the contract methods | State, `New`, and the contract methods |
| `keys.go`    | Keys                                   | Keys                                   |
| `mouse.go`   | Mouse                                  | Mouse                                  |
| `view.go`    | Drawing                                | Drawing                                |
| `load.go`    | Commands and their messages            |                                        |
| `listing.go` | Rows, where the view lists any         |                                        |
| `calls.go`   |                                        | The work it runs and the results       |
| `spec.go`    |                                        | Its `dialog.Spec`                      |

Split a file that would be longer than 400 lines by part, such as `view.go` and `table.go`. Put a small message or helper in the file for its role.

## Components and Regions

- Put what two screens draw alike in `components/<component>`. A component takes its content as values and imports no view, dialog, player, or part of the screen.
- Put copy that several screens share in `components/caption`. Put how a source looks in `components/sourcecard`.
- The parts around the open view are regions, such as `header`, `sidebar`, `player`, and `upnext`. A region imports only the components and the foundations.
- `screen/frame` draws the regions. `screen/mouse` maps clicks and the wheel to actions.
- Ask the terminal a question with `query.Terminal`, never with `tea.Raw`. Its answer can otherwise reach the passphrase prompt or the shell as typed text.

## Assembly

- `assembly` connects the screens to the services. `assembly.Options` holds what they need.
- The TUI root holds only `doc.go`, `tui.go`, and this file.
- The TUI imports no source driver and no `ipc` package except `ipc/tty`.

## Tests

- Golden tests compare frames at 80×24, 120×36, and 200×50 with the exported boards in `testdata/design`. Read them through `designtest`.
- Tests of the full frame are in `designtest/boards`.
- `designtest/accounts` has a fake for each kind of account.
