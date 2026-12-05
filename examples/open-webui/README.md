<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# Open WebUI and Ollama

Requires [Microstacks alpha.2](https://github.com/microstacks/shell/releases/tag/v0.1.0-alpha.2) or later.

## Structure

Router: Traefik.

```text
/                      Open WebUI (component)
|-- ollama             Ollama (service)
`-- qwen2.5-0.5b       Model download (one-shot service)
    `-- ollama         -> /ollama
```

## Deploy

```sh
stack deploy github.com/microstacks/open-webui
```

Open [Open WebUI](http://open-webui.microstacks.local/) after Ollama finishes downloading `qwen2.5:0.5b`.
