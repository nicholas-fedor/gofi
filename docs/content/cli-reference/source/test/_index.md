---
title: "gofi source test"
linkTitle: "test"
description: "Sign in to a source with its stored credentials"
type: docs
---

Sign in to a source with its stored credentials

Sign in to a source with its stored credentials. It runs beside a running gofi, apart from a SoundCloud source, whose test renews its sign-in and so needs gofi to be quit first.

## Usage

```text
gofi source test NAME [flags]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
