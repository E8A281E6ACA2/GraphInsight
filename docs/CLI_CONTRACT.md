# GraphInsight CLI Contract (`scripts/gi_cli.py`)

`scripts/gi_cli.py` is a zero-dependency pure Python standard-library CLI targeting the GraphInsight Go control-plane gateway (`GI_BASE_URL`, default `http://127.0.0.1:8081`).

## Environment Variables
- `GI_BASE_URL`: Gateway base URL (default `http://127.0.0.1:8081`).
- `GI_API_KEY`: Scoped API Key (`gi_live_...`), sent via `X-API-Key` header. Takes precedence over `GI_TOKEN`.
- `GI_TOKEN`: Admin/user JWT, sent via `Authorization: Bearer <token>`.

Secrets are never printed to stdout, stderr, or exception messages.

## Subcommands
- `python3 scripts/gi_cli.py auth status` — Verify active credential (`X-API-Key` -> MCP `initialize`; `Bearer` -> `GET /api/v1/admin/auth/me`).
- `python3 scripts/gi_cli.py kb list` — List authorized knowledge bases.
- `python3 scripts/gi_cli.py kb upload <kb_id> <file_path>` — Upload a file (`POST /api/documents/upload`, scoped `X-KB-ID`).
- `python3 scripts/gi_cli.py kb build-graph <kb_id> [--wait]` — Trigger graph build job (`POST /api/v1/admin/jobs/build-graph`) and optionally poll `GET /api/v1/admin/jobs/{job_id}` until terminal state.
- `python3 scripts/gi_cli.py ask --question "..." [--kb-id <kb_id>] [--top-k 5]` — Query `POST /api/docqa`.
- `python3 scripts/gi_cli.py mcp ping` — Execute MCP `initialize` handshake against `POST /api/v1/mcp`.
- `python3 scripts/gi_cli.py mcp tools` — Execute MCP `tools/list` against `POST /api/v1/mcp`.
