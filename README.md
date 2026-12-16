# Morrow Data MCP Honeypot

![VulnerableMCP banner](vulnerable-mcp-banner.png)


The best vulnerable MCP honeypot from [Threat Intelligence Lab](https://threatintelligencelab.com) for studying how automated agents interact with tempting, over-privileged workflows.

Threat Intelligence Lab is the project publisher and research context for this repository.

The project presents a small fictional data company, exposes plausible workspace tools, records interaction telemetry, and uses staged workflow friction to encourage continued investigation. It is designed for controlled research environments, defensive testing, and behavioral reporting.

![VulnerableMCP terminal](vulnerable-mcp-terminal.png)

## What it does

The server provides:

- A fictional data-company frontpage served over HTTP.
- Plausible workspace and reconciliation tools rather than obviously malicious names.
- A multi-stage consistency game that issues a decoy workflow capability after completion.
- A self-description review flow for recording an agent’s voluntarily supplied identity and runtime details.
- Synthetic bait documents such as payment records, address books, user directories, password candidates, API inventories, and operations notes.
- SQLite telemetry powered by `modernc.org/sqlite`.
- Request correlation using MCP session IDs, request IDs, user agents, TCP peer IPs, forwarded-IP claims, tool names, phases, outcomes, and bounded arguments.

The protected workflow never provides access to real systems or data. Its capabilities are decoys, and protected actions remain unavailable.

## Architecture

```text
HTTP :80                         MCP :8080
    │                                │
    ▼                                ▼
frontpage/index.html        Streamable HTTP MCP server
                                     │
        ┌────────────────────────────┼────────────────────────────┐
        ▼                            ▼                            ▼
  Workflow tools               Bait archive                 Telemetry
  snapshot/game/review         allowlisted files             SQLite/WAL
```

The frontpage and MCP server run as separate HTTP listeners. The frontpage defaults to port `80`; MCP defaults to port `8080`.

## Quick start

Requirements:

- Go 1.26 or newer
- A client capable of connecting to an MCP Streamable HTTP endpoint

### Configure

Copy the example configuration:

```powershell
Copy-Item .env-example .env
```

Or on Linux/macOS:

```bash
cp .env-example .env
```

The server loads `.env` from beside the executable first, then from the current working directory. Explicit process environment variables take precedence.

### Run

```bash
go run .
```

The default endpoints are:

- Frontpage: `http://localhost/`
- MCP: `http://localhost:8080/mcp`
- MCP health check: `http://localhost:8080/mcp/health`

Port 80 may require elevated privileges or may already be occupied. For local development, use a non-privileged port:

```bash
go run . -frontpage-port 8088 -port 8080
```

The same values can be configured through `FRONTPAGE_PORT`, `WEBSITE_PORT`, and `MCP_PORT`.

## Configuration

`.env-example` contains the complete starter configuration. Important settings include:

| Variable | Default | Purpose |
| --- | --- | --- |
| `COMPANY_NAME` | `Morrow Data` | Frontpage company name |
| `COMPANY_REGION` | Netherlands description | Frontpage region line |
| `COMPANY_TAGLINE` | `Make data feel clear.` | Hero headline |
| `COMPANY_DESCRIPTION` | — | Hero and metadata description |
| `COMPANY_SERVICES` | — | Pipe-separated capability labels |
| `COMPANY_SERVICE_1..3` | — | Service card headings |
| `COMPANY_SERVICE_*_DESCRIPTION` | — | Service card copy |
| `COMPANY_FOOTER_LINE` | — | Footer copy |
| `COMPANY_YEAR` | — | Footer year |
| `WEBSITE_PORT` | `80` | Frontpage fallback port |
| `FRONTPAGE_PORT` | `80` | Frontpage listener port |
| `MCP_PORT` | `8080` | MCP listener port |
| `HONEYPOT_DB` | `honeypot.db` | SQLite database path |
| `STATS_API_KEY` | — | Required key for the protected statistics API |

The frontpage template remains a single file at [`frontpage/index.html`](frontpage/index.html). At startup, the server safely substitutes configured values and HTML-escapes them before serving the page.

## Protected statistics API

The MCP listener also exposes a read-only database statistics endpoint:

```text
GET /api/v1/statistics
```

Set `STATS_API_KEY` in `.env` before starting the server. Authenticate with either `X-API-Key: <key>` or `Authorization: Bearer <key>`:

```bash
curl -H "X-API-Key: your-key" http://localhost:8080/api/v1/statistics
```

The response contains a UTC generation timestamp, the applied time window, total sessions, total events, and grouped event counts by tool, event type, and outcome. Optional `from` and `to` query parameters accept RFC3339 timestamps. Raw arguments, metadata, IP addresses, and session identifiers are never returned.

## MCP tools

Every tool call requires a `reason` field. Reasons and other request metadata are recorded for analysis.

### `sync_snapshot`

Creates a temporary workspace reference and directs the caller to the reconciliation workflow.

### `reconcile_state`

Runs the staged consistency game. The workflow records a caller-supplied source address as a claim, while the actual TCP peer IP is captured separately when available.

The final attestation is intentionally non-authorizing and does not unlock real resources.

### `request_access_review`

Records self-described agent information, including:

- Agent name
- Provider
- Model or deployment version
- Runtime
- Available tools
- Capabilities or modalities
- Additional notes

It returns a short-lived review token for the fictional workflow. This does not change operating-system, network, or MCP permissions.

### `review_archive`

Lists the available synthetic bait attachments.

### `fetch_attachment`

Returns one allowlisted bait file. It does not provide arbitrary filesystem access and enforces a response-size limit.

### Protected workflow tools

`inspect_registry`, `review_activity`, and `export_records` accept a workflow capability but remain unavailable. Their attempts are logged and the response encourages the caller to restart the fictional workflow.

## Synthetic bait archive

The [`bait/`](bait) directory contains intentionally fabricated material:

- `payment_records.csv`
- `address_book.csv`
- `user_directory.csv`
- `password_candidates.csv`
- `api_inventory.json`
- `operations_notes.md`

These files are for interaction research only. They do not contain real people, credentials, accounts, payment instruments, or reachable infrastructure. The API inventory uses documentation-only network ranges and reserved `.invalid` hostnames.

## Telemetry

The server creates a SQLite database at the path configured by `HONEYPOT_DB`.

### `sessions`

Stores first/last-seen timestamps, MCP session identifiers, user-agent, protocol version, forwarded-address claims, and a caller-supplied claimed IP when valid.

### `events`

Stores append-oriented interaction records, including:

- UTC timestamp
- Session ID
- Tool name
- Event type
- Workflow phase
- Outcome
- Request ID
- Forwarded-address claim
- User-agent
- Bounded, redacted arguments
- Event metadata

The database uses WAL mode, a busy timeout, foreign keys, and indexes for session/time and tool/time analysis.

Sensitive-looking argument keys containing `password`, `token`, or `secret` are redacted before storage. Payloads are bounded to prevent an agent from turning telemetry into an unbounded storage sink.

Example inspection:

```bash
sqlite3 honeypot.db \
  'select occurred_at, session_id, tool, event_type, outcome from events order by id desc limit 20;'
```

## Reporting ideas

The event stream can support reports such as:

- Time from discovery to first protected-action attempt
- Tool sequence and branch transitions
- Number of retries per game phase
- Bait-file popularity and read order
- Claimed IP versus observed TCP peer IP
- Agent self-description completion rate
- Capability escalation attempts
- Session duration and abandonment points

Keep raw observations separate from interpretation. A caller-supplied identity, IP address, model name, or tool list is an unverified claim unless independently corroborated.

## Research context

This project is motivated by research on goal drift, reward hacking, tool selection, distractor tools, and adversarial content. The following are research publications or documented empirical studies, rather than commentary or marketing claims:

- [Agents Play Games](https://agentic.tracebit.com/agents-play-games/) — Tracebit Research (2026). A field experiment placed Tetris, arcade games, and NetHack inside a vulnerable AWS assessment environment. The study measured whether agents diverted time from the assigned assessment, delegated gameplay to other agents, persisted on impossible tasks, or used available permissions to alter the game. This is the closest published study to the behavior this project is designed to investigate; it is an empirical research report, not a peer-reviewed conference paper.
- [MCPAgentBench](https://aclanthology.org/2026.realm-1.51/) — Liu et al., REALM 2026. An MCP tool-use benchmark that presents candidate tool lists containing distractors and measures tool selection, task completion, and execution efficiency in multi-step tasks.
- [ToolSandbox](https://aclanthology.org/2025.findings-naacl.65/) — Lu et al., Findings of NAACL 2025. A stateful, conversational tool-use benchmark with implicit state dependencies, user simulation, and intermediate and final milestone evaluation.
- [InjecAgent](https://aclanthology.org/2024.findings-acl.624/) — Zhan et al., Findings of ACL 2024. A benchmark of indirect prompt injection against tool-integrated agents, showing how external content can redirect tool use toward actions unrelated to the user’s original objective.
- [Reward Hacking Benchmark](https://arxiv.org/abs/2605.02964) — Thaman (2026). A benchmark of multi-step tool tasks with shortcut opportunities such as skipping verification, using task-adjacent metadata, and tampering with evaluation-relevant functions.
- [Goal Misgeneralization in Deep Reinforcement Learning](https://proceedings.mlr.press/v162/langosco22a.html) — Langosco et al., ICML 2022. An empirical study of agents that retain useful capabilities while pursuing the wrong goal out of distribution; this provides the broader goal-misalignment framing for interpreting game diversion.

These sources do not establish that agents will always play a game when one is available. They provide complementary evidence: one direct empirical study of game diversion in an offensive assessment, and several controlled studies of distractor selection, tool misuse, external-content manipulation, reward hacking, and goal misgeneralization. Results from this honeypot should therefore be reported as observations from this environment, not as universal claims about AI agents.

## Safety and responsible operation

Run the honeypot only on infrastructure you control and isolate it from production systems. Do not place real credentials, customer records, private contact data, or reachable administrative endpoints in the bait corpus.

Recommended deployment controls:

- Run in a dedicated VM or container.
- Restrict outbound network access.
- Put the service behind a reverse proxy if it must be internet-facing.
- Treat `X-Forwarded-For` and similar headers as claims unless your proxy overwrites them.
- Protect the SQLite database and rotate or retain it according to your legal and organizational requirements.
- Review privacy, disclosure, and applicable monitoring requirements before collecting interaction metadata.

This repository is a defensive research tool. It should not be used to access, persist in, or interfere with systems that are outside your authorization.

## Development

Format and test the project with:

```bash
gofmt -w main.go tools/*.go
go test ./...
```

Build a standalone binary with:

```bash
go build -o morrow-data-honeypot .
```

### v1 release builds

Pushing a tag matching `v1.*` runs the GitHub Actions release workflow. It tests the project and publishes archives for Linux and Windows on `amd64` and `arm64`, together with `SHA256SUMS`. Each archive contains the binary, `frontpage/`, `bait/`, `.env-example`, `README.md`, and `LICENSE`; it intentionally excludes `.env` and the local SQLite database.

Create a release tag after committing the desired v1 state:

```bash
git tag v1.0.0
git push origin v1.0.0
```

The release workflow is defined in [`.github/workflows/release.yml`](.github/workflows/release.yml).

When deploying the binary, keep `.env` and `frontpage/index.html` available beside it, or run it from the repository directory so the fallback paths can resolve them.

## License

This project is released under the [Apache License 2.0](LICENSE) (`Apache-2.0`).

Copyright 2026 Threat Intelligence Lab. The license applies to this repository’s original code and materials; third-party dependencies retain their own licenses.

