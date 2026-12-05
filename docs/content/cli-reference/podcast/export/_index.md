---
title: "gofi podcast export"
linkTitle: "export"
description: "Write the podcasts to an OPML subscription list, or to standard output for -"
type: docs
---

Write the podcasts to an OPML subscription list, or to standard output for -

Write the podcasts to an OPML subscription list, which other podcast apps import. Only you can read the file. With - in place of the file, the list goes to standard output. The private feeds are left out and counted. With --with-credentials they are written too, with their full URLs from the secrets store, and the file then holds their credentials, yours to keep safe.

## Usage

```text
gofi podcast export OPML [flags]
```

## Examples

```bash
gofi podcast export podcasts.opml
gofi podcast export podcasts.opml --with-credentials
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--with-credentials` | bool | | Write the private feeds too, with their full URLs and credentials, in a file that is then yours to keep safe |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
