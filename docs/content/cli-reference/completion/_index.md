---
title: "gofi completion"
linkTitle: "completion"
description: "Generate the autocompletion script for the specified shell"
type: docs
---

Generate the autocompletion script for the specified shell

Generate the autocompletion script for gofi for the specified shell.
See each sub-command's help for details on how to use the generated script.

## Usage

```text
gofi completion [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi completion bash](/cli-reference/completion/bash/) | Generate the autocompletion script for bash |
| [gofi completion fish](/cli-reference/completion/fish/) | Generate the autocompletion script for fish |
| [gofi completion powershell](/cli-reference/completion/powershell/) | Generate the autocompletion script for powershell |
| [gofi completion zsh](/cli-reference/completion/zsh/) | Generate the autocompletion script for zsh |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
