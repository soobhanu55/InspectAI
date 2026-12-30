# InspectAI: camera inspection for steel surfaces

[![CI](https://github.com/soobhanu55/InspectAI/actions/workflows/ci.yml/badge.svg)](https://github.com/soobhanu55/InspectAI/actions/workflows/ci.yml)

A camera takes a picture of every part. InspectAI finds the surface defects, stores each result and raises an alarm when something changes, for example a dirty lens or a different mix of defects. For a single picture, an assistant searches the quality documents and suggests a likely cause.

## Results

| What | Result |
|---|---|
| Finding defects, 180 test images the model never saw | mAP50 **0.750** over six defect types; best 0.945 (patches), weakest 0.449 (crazing) |
| Noticing a camera fault such as a blurred lens | **200 of 200** test runs, after 40 frames (median) |
| False alarms on a healthy line | 1 of 200 runs |
| Frames lost when Redis or the bridge restarts | **0 of 600**; the first bridge, in Python, lost about 340 and 160 |
| Smaller model for a CPU (INT8) | 3.3 MB instead of 12.1 MB, 3 times faster, mAP50 0.679 instead of 0.688 |
| Run on Azure Kubernetes, 24 December 2026 | 40 of 40 frames arrived; cluster deleted afterwards |

The camera faults were added to real test images, and the camera is a replay of those images. It has not run in a factory.

## How it works

```mermaid
flowchart LR
  C[Camera] -->|MQTT| B[Go bridge] --> R[(Redis Stream)] --> W[Worker<br>YOLOv8n]
  W --> T[(TimescaleDB)]
  W --> L[(SQLite log)]
  W --> M[Monitor] --> A[Alarms]
  P[Single picture] --> F[FastAPI<br>YOLOv8n] --> S[Document search<br>and reranking] --> G[LLM: likely cause]
```

- **No frame is forgotten.** The bridge confirms a frame only after Redis has stored it. If a worker crashes, another one takes over its frames.
- **The alarm is statistics, not a guess.** The monitor compares the last 100 frames with a healthy start of the line and needs two bad checks in a row.
- **The language model stays out of the fast path.** It runs only when someone asks about one picture.

## Run it

You need Docker and a free [Groq](https://console.groq.com) key for the assistant.

```bash
git clone https://github.com/soobhanu55/InspectAI
cd InspectAI
cp .env.example .env          # add GROQ_API_KEY
docker compose up --build     # website on localhost:3000, API on localhost:7860
```

With the camera stream: `docker compose --profile stream up -d`. Compose starts the Python bridge; the Helm chart can use the Go one (`bridge.implementation=go`). The simulated camera, Kubernetes, Helm and Azure are in [docs/DETAILS.md](docs/DETAILS.md).

## Where things are

| Folder | What |
|---|---|
| `backend/` | API, detector, stream worker, monitor, document search |
| `bridge-go/` | MQTT to Redis bridge in Go |
| `frontend/` | React website |
| `finetune/` | Training and shrinking the detector |
| `deploy/` | Kubernetes, Helm chart, Terraform for Azure |
| `warehouse/`, `powerbi/` | dbt models on DuckDB, data and measures for Power BI |

108 backend tests run on every push against real Redis, Mosquitto and TimescaleDB, and the whole stream is tested inside a small Kubernetes cluster.

## Limits

- Every training image contains a defect, so a sudden rise in defects is not tested.
- The quality of the assistant's answers is not measured. The savings in euros it mentions are written by the language model, not calculated.
- There is no login, and the message broker accepts anyone inside its network. Both are needed before real use.

More: [all details and limits](docs/DETAILS.md) · [monitor report](docs/monitoring_eval.md) · [smaller model](docs/inference_optimization.md) · [Azure run](docs/azure_run.md)

MIT licence.
