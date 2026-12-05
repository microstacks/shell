<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# AI Chatbot (OpenWebUI + Ollama)

Requires [Microstacks alpha.2](https://github.com/microstacks/shell/releases/tag/v0.1.0-alpha.2) or later.

Source: [microstacks/chatbot](https://github.com/microstacks/chatbot).

## Recommended Setup

For a single-user trial, use a Linux host with Docker Swarm, 4 CPU cores,
8 GB of RAM, and 20 GB of free disk space. The default
[`qwen2.5:0.5b`](https://ollama.com/library/qwen2.5:0.5b) model runs on the CPU;
no GPU is required. The first deployment needs internet access to download
the container images and model.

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
stack deploy github.com/microstacks/chatbot
```

Open [Open WebUI](http://chatbot.microstacks.local/) after Ollama finishes downloading `qwen2.5:0.5b`.
