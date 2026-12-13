# The OVMS embedding backend

Spoon's `ovms` backend clusters forks using a **local OpenVINO Model Server**
over HTTP instead of embedding in-process. It is the zero-friction path to
semantic clustering: no `-tags openvino` build, no model files on disk, no
GPU kernel JIT in the spoon process. The server owns the model and the
device; spoon just POSTs text and reads vectors.

It sits between the two in-process backends:

| | builtin | **ovms** | openvino |
|---|---|---|---|
| Setup | none | a running OVMS | `-tags openvino` + model dir |
| Quality | lexical TF-IDF | dense encoder | dense encoder |
| GPU | no | yes (server-side) | yes (in-process) |
| Build tag | — | — | `openvino` |

## When it is used

Resolution order is **flag > env > config file > OVMS auto-detect >
builtin**. When no backend is configured anywhere and a local OVMS answers
`GET /v2/health/ready`, spoon adopts it and says so on stderr:

```
note: using OVMS embeddings (ovms:nomic-ai/nomic-embed-text-v1.5); pass
--embedder-backend builtin or set SPOON_NO_OVMS=1 to opt out
```

The probe has a 2-second ceiling and returns instantly on a refused
connection, so the no-server path stays effectively free. `SPOON_NO_OVMS=1`
disables auto-detect entirely. The probe is skipped under `--no-cluster`
(no embedder is used) and when a test hook is installed.

## Configuration

```sh
# explicit, one run
spoon --embedder-backend ovms --ovms-url http://127.0.0.1:8978 golang/go

# explicit, persistent
export SPOON_EMBEDDER_BACKEND=ovms
export SPOON_OVMS_URL=http://127.0.0.1:8978
export SPOON_OVMS_MODEL=nomic-ai/nomic-embed-text-v1.5
```

Or in `~/.config/spoon/config.json`:

```json
{
  "version": 1,
  "embedder": {
    "backend": "ovms",
    "url": "http://127.0.0.1:8978",
    "model": "nomic-ai/nomic-embed-text-v1.5"
  }
}
```

`spoon setup` probes for OVMS and, when one is serving and no embedder is
configured, writes `backend: "ovms"` for you — no download.

Defaults match the local deployment (`systemd` service `ovms`):

| Setting | Default | Flag / env |
|---|---|---|
| Base URL | `http://127.0.0.1:8978` | `--ovms-url` / `SPOON_OVMS_URL` |
| Model | `nomic-ai/nomic-embed-text-v1.5` | `--ovms-model` / `SPOON_OVMS_MODEL` |
| Max batch | 32 texts/request | (config only) |
| Timeout | 180 s/request | (config only) |

Vector width is **not** configured — spoon embeds one probe text at startup
and learns the dimension from the response (768 for nomic-embed-text-v1.5).
A model that returns a wrong-width vector mid-run is a hard error, never a
silently corrupted cluster.

## How it works

The backend POSTs to OVMS's OpenAI-compatible `POST /v3/embeddings`:

```json
{ "model": "nomic-ai/nomic-embed-text-v1.5", "input": ["text one", "text two"] }
```

and reads back `{"data": [{"embedding": [...], "index": 0}, ...]}`. Pooling
and L2 normalization are server-side properties of the deployed model, so the
cluster cache is keyed by model name (`ovms:<model>`) — switching models
never serves stale clusters. Responses are reordered by their `index` field
before use, so OVMS is free to return them out of order. Blank modality
blobs become zero vectors locally and are never sent.

The default `--cluster-epsilon` is 0.35 (like `openvino`): dense-encoder
cosines separate at a tighter scale than the lexical embedder's 0.55. With a
semantic backend active, forks also get the zero-shot `category` facet.

## Fail-fast, never silent

Like the in-process `openvino` backend, an `ovms` backend that cannot serve
**aborts the run** rather than quietly degrading to lexical clustering — a
misconfigured server is never mistaken for a working one. Auto-detection is
the only path that falls back to builtin, and only because no server was
asked for.

## Known failure modes

These come from the OVMS deployment notes and are surfaced as actionable
spoon errors:

- **Wedged GPU context.** A GPU exec-queue reset can wedge the server's GPU
  context: `/v2/health/ready` stays `200` while `/v3/embeddings` returns
  `400` with a `RET_CHECK` at `embeddings_calculator_ov.cc:384`. Spoon
  detects the `RET_CHECK` signature and tells you to wait for the OVMS
  watchdog (it re-probes every ~2 min and restarts) or run
  `systemctl restart ovms`.
- **First-inference latency.** On Intel Arc the first request after a
  service restart JIT-compiles GPU kernels (60–180 s). The 180 s request
  timeout covers it; warm requests return in milliseconds.
- **Model name with a slash.** Served names like
  `nomic-ai/nomic-embed-text-v1.5` are sent in the JSON body (not the URL),
  so no encoding pitfall applies — but the name must match an
  `AVAILABLE` model in `GET /v1/config`.

## Verifying the server by hand

```sh
curl http://127.0.0.1:8978/v2/health/ready          # 200 = ready
curl http://127.0.0.1:8978/v1/config                # per-model AVAILABLE status
curl http://127.0.0.1:8978/v3/embeddings \
  -H 'Content-Type: application/json' \
  -d '{"model":"nomic-ai/nomic-embed-text-v1.5","input":"test"}'
```
