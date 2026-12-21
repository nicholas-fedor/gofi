---
title: "gofi doctor"
linkTitle: "doctor"
description: "Check that gofi can run on this system"
type: docs
---

Check the audio output, ffmpeg, the desktop session, the OS keyring, and what YouTube needs. A warning turns off one feature. A failure needs fixing.

While gofi runs, doctor reports the audio output and ffmpeg it uses. The keyring check reads no credentials.

## Usage

```text
gofi doctor [flags]
```
