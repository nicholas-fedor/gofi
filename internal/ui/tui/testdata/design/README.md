# Design reference frames

Plain-text frames reconstructed from the locked Penpot boards (file "tui", boards named
`screen / ...`). Each cell holds the character the board shows. Cover art cells are spaces,
because art is drawn with background colors only.

The TUI golden tests render the same sample state and must match these files exactly. Change
the design in Penpot first, then regenerate these files from the boards.

One value differs from the boards. The boards show "12 · 58 min" in the UP NEXT header, but the
twelve durations they list add up to 65 minutes, so these files show "12 · 65 min".
