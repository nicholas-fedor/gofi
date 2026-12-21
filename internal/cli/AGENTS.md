# Command Line

- Put each command in its own `cmd/<command>` package. Put the commands that control the running gofi in `cmd/control`.
- `command.go` holds the cobra definitions. Put the work in one file per subcommand, named for the subcommand.
- Keep domain logic in the domain packages.
- Define every flag in `flags/<command>`.
- Register commands in `cmd.NewRootCmd`.
- Open the data directory through `internal/session`, which connects to the running gofi or opens its own session. `internal/cli/owner` hands the session to a command.
- Print through `internal/cli/output`, ask through `internal/cli/confirm`, and format counts and times through `internal/format`.
- Get the player as a `cmd.Player` from `internal/app`. Never build it in a command.
- `version`, `help`, and `config` never open the audio output or the TUI.
- Do not import a source driver except in the files the `frontends-above-drivers` rule allows. Otherwise, call a driver's tool through a function that `internal/app` passes in.
- `gofi` without a subcommand first opens the TUI of `gofi serve` through `internal/session/attach`. It starts the systemd service when one is installed and runs its own player when there is nothing to attach to.
