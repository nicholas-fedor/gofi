---
title: "gofi config"
linkTitle: "config"
description: "Read and change settings"
type: docs
---

Read and change settings

## Usage

```text
gofi config [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi config export](/cli-reference/config/export/) | Write settings as TOML to FILE, or to standard output without one or for - |
| [gofi config get](/cli-reference/config/get/) | Print a setting |
| [gofi config import](/cli-reference/config/import/) | Apply settings from a TOML file |
| [gofi config list](/cli-reference/config/list/) | List every setting |
| [gofi config reset](/cli-reference/config/reset/) | Restore a setting, or every setting, to its default |
| [gofi config set](/cli-reference/config/set/) | Change a setting. Lists take one value per argument |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
