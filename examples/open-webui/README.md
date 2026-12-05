<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# Open WebUI and Ollama

Run Open WebUI as the root component and Ollama as a service dependency.
Open WebUI reaches Ollama at `127.0.0.1:11434`. A one-shot service pulls
`qwen2.5:0.5b` after Ollama is reachable.

This example downloads a model in addition to its container images. Allow
extra disk space, memory, and time for the first deployment.

## Deploy

Run in a fresh working directory:

```sh
stack map \
  --arguments=--providers.docker=true \
  --label 'traefik.http.routers.default.rule=PathPrefix(`/`)' \
  --label 'traefik.http.services.default.loadbalancer.server.url=http://127.0.0.1:80' \
  traefik:v3.4 open-webui

stack mount \
  --env OLLAMA_BASE_URL=http://127.0.0.1:11434 \
  --env RAG_EMBEDDING_ENGINE=ollama \
  --env RAG_EMBEDDING_MODEL=qwen2.5:0.5b \
  ghcr.io/open-webui/open-webui:v0.6.25 open-webui/

stack import --env GODEBUG=tlsmlkem=0 ollama/ollama:0.32.5 open-webui/ollama

stack import --no-restart --mask 11434/tcp --require 127.0.0.1:11434 \
  ollama/ollama:0.32.5 open-webui/qwen2.5-0.5b -- \
  ollama pull qwen2.5:0.5b

stack import open-webui/ollama open-webui/qwen2.5-0.5b/ollama

stack deploy --stage open-webui open-webui.microstacks.local
stack snap -r open-webui.microstacks.local

stack ls -r open-webui
stack ps -r open-webui.microstacks.local
stack logs open-webui.microstacks.local/qwen2.5-0.5b/1
```

Open [Open WebUI](http://open-webui.microstacks.local/) and create the first
account. After the pull finishes, select `qwen2.5:0.5b` and send a test message.

## Clean Up

```sh
stack kill -r open-webui.microstacks.local
stack rm -r open-webui
```
