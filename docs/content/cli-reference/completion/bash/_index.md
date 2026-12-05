---
title: "gofi completion bash"
linkTitle: "bash"
description: "Generate the autocompletion script for bash"
type: docs
---

Generate the autocompletion script for bash

Generate the autocompletion script for the bash shell.

This script depends on the 'bash-completion' package.
If it is not installed already, you can install it via your OS's package manager.

To load completions in your current shell session:

```text
source <(gofi completion bash)
```

To load completions for every new session, execute once:

**Linux:**

```text
gofi completion bash > /etc/bash_completion.d/gofi
```

**macOS:**

```text
gofi completion bash > $(brew --prefix)/etc/bash_completion.d/gofi
```

You will need to start a new shell for this setup to take effect.

## Usage

```text
gofi completion bash
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--no-descriptions` | bool | | disable completion descriptions |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
