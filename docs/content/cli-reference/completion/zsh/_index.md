---
title: "gofi completion zsh"
linkTitle: "zsh"
description: "Generate the autocompletion script for zsh"
type: docs
---

Generate the autocompletion script for zsh

Generate the autocompletion script for the zsh shell.

If shell completion is not already enabled in your environment you will need
to enable it.  You can execute the following once:

```text
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

To load completions in your current shell session:

```text
source <(gofi completion zsh)
```

To load completions for every new session, execute once:

**Linux:**

```text
gofi completion zsh > "${fpath[1]}/_gofi"
```

**macOS:**

```text
gofi completion zsh > $(brew --prefix)/share/zsh/site-functions/_gofi
```

You will need to start a new shell for this setup to take effect.

## Usage

```text
gofi completion zsh [flags]
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--no-descriptions` | bool | | disable completion descriptions |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
