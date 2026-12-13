# Pathfinder: learning paths beyond your stack

Pathfinder takes a developer's current skills and a goal (a role, a project or a new stack) and
returns a personal learning path made of steps of **20 minutes or less**. It skips what you
already know from another language, keeps foundations first, survives missed days without a
backlog, and has an agent you can **argue with** about the order.

Built for the Proxify "Go beyond your stack" challenge ([brief](CHALLENGE.md)).

- **Stack:** Go 1.24, standard library only (no third-party Go modules). htmx 2 is embedded for the UI.
- **Interface:** web UI at `/` and a JSON API under `/api`
- **Agent:** Claude via the Anthropic Messages API, with a rule-based fallback
- **Decision log:** [`.worklog/README.md`](.worklog/README.md) · **Agent setup:** [`AGENTS.md`](AGENTS.md)

## Run it

You need Go 1.24 or newer.

```sh
go run ./cmd/pathfinder
# open http://localhost:8080 and click "load the demo"
```

With the LLM (optional; everything works without it, answered by rules):

```sh
export ANTHROPIC_API_KEY=...        # read from the environment only, never stored
go run ./cmd/pathfinder
```

| Flag | Default | What it does |
|---|---|---|
| `-addr` | `:8080` | listen address |
| `-data` | `pathfinder-data.json` | where profiles are stored |
| `-skills` | `skills.json` | the skill graph |
| `-model` | `claude-sonnet-5-5` | Claude model for the agent |
| `-llm-timeout` | `20s` | how long to wait for Claude before answering from rules |
| `-llm-off` | `false` | start with the LLM switched off |
| `-demo` | `true` | show the demo clock (+1 day / +3 days) |

`ANTHROPIC_BASE_URL` can point the client at a proxy or gateway.

Tests: `go vet ./... && go test -race ./...`

## The five capabilities

| # | Capability | Where | How |
|---|---|---|---|
| 1 | **Skill profile** | board section 1, `POST /api/profiles`, `PUT /api/profiles/{id}/skills/{skill}` | skills with level 1–5 and years. Import from pasted text, a PDF (CV or LinkedIn "Save to PDF") or a portfolio URL, with a review step before anything is saved. |
| 2 | **Gap analysis** | sections 2–3, `GET /api/profiles/{id}` → `gap` | the goal is a target plus the daily time you commit to it (the pace you aim for). Goal skills are classified as **have**, **skip** (covered by something you know: Laravel covers REST APIs), **fast-track** (learn only the differences: PHP → Go), **brush-up** (level 1–2) or **missing**. Unmet prerequisites are pulled in. Add or remove skills by hand. |
| 3 | **Learning path** | section 5, `path` | ≤20-minute steps, ordered so prerequisites come first. Fast-track steps teach the differences ("PHP → Go: classes→structs, exceptions→errors"). |
| 4 | **Progress check** | section 4, `progress`, `PUT /api/profiles/{id}/done/{step}` | marks steps done, says what's next, plans today's session within your budget and gives a finish date. After a break you get a five-minute recap, never a catch-up pile. Every change returns a **diff**: steps added and dropped, which finished steps stay finished, and the new next step. |
| 5 | **Agent feature** | section 6 and the goal box | Claude maps free-text goals to skills, reads CVs, and **argues about step order**. Code has the final say: a move that breaks a prerequisite is refused even if the model says yes. |

### How the agent fails safely

- Every Claude call has a timeout. On an error, timeout or output that fails validation, the
  answer comes from the rule-based twin, and the UI says so: "⚙ Rules · LLM timed out".
- Claude's output is validated: skill names must exist in `skills.json`, levels and years are
  clamped, and moves must name skills on the path. Anything else counts as a failure, and the rules answer instead.
- CVs and portfolio pages are treated as data; extracted skills are only suggestions until you
  accept them.
- **Simulate outage** in the header switches Claude off live; **Reconnect** switches it back.

## Demo script (≈3 minutes)

1. **Profile:** load the demo (Sam, a Laravel developer). Import a pasted CV to show suggestions with evidence.
2. **Goal:** type "Backend engineer shipping Go services on Kubernetes", then click Map goal. Claude's summary appears, and anything it found that isn't in the graph is listed as unmapped.
3. **Gap:** Go is fast-tracked via PHP and REST API is skipped via Laravel. Remove Redis and watch the diff.
4. **Path and progress:** tick today's step, then click **+3 days**. You get a welcome back, a recap, and a later finish date.
5. **Agent:** "Docker before Go" gets pushback, then *Do it my way anyway*. "Kubernetes before Docker" is refused by the prerequisite check. Click **Simulate outage** and argue again: the rules answer.

## How it's built

```
cmd/pathfinder      wiring: flags, logging, graceful shutdown
internal/skillgraph skills.json loader, validated (ids, parents, cycles)
internal/catalog    roles, prerequisites, transfer rules ("you know X"), step templates
internal/profile    the profile model and validation
internal/store      JSON file store, atomic writes, read-modify-write under one lock
internal/gap        gap analysis
internal/path       path building (topological order), progress, diffs
internal/advisor    Advisor interface: Claude, Rules, Fallback
internal/importer   SSRF-safe page fetcher, PDF checks
internal/app        use cases shared by the API and the UI
internal/httpapi    JSON API
internal/web        html/template + htmx UI
```

Design decisions and trade-offs are in the [decision log](.worklog/README.md).

## JSON API

| Method and path | Body | Returns |
|---|---|---|
| `GET /api/skills`, `GET /api/skills/{id}` | | skills, with ancestors, children and prerequisites |
| `GET /api/roles` | | preset goal roles |
| `POST /api/profiles` | `{"name","minutes_per_day","skills":[{"skill":"PHP","level":4,"years":6}]}` | profile |
| `GET /api/profiles/{id}` | | profile, gap, path and progress |
| `PUT /api/profiles/{id}/goal` | `{"kind":"role","text":"Go backend developer"}` or `{"role":"devops"}` | view, diff and how the goal was mapped |
| `PUT` / `DELETE /api/profiles/{id}/skills/{skill}` | `{"level","years"}` | view and diff |
| `POST /api/profiles/{id}/skills` | `{"skills":[...]}` | view and diff (used after import review) |
| `PUT` / `DELETE /api/profiles/{id}/gap/{skill}`, `DELETE /api/profiles/{id}/gap` | | view and diff |
| `PUT` / `DELETE /api/profiles/{id}/done/{step}` | | view and diff |
| `POST /api/profiles/{id}/argue` | `{"message":"Docker before Go"}` | decision, reply, proposed order |
| `PUT` / `DELETE /api/profiles/{id}/order` | `{"order":[...]}` | view and diff |
| `POST /api/import/text`, `/url`, `/pdf` (multipart `file`) | | suggested skills |
| `GET` / `PUT /api/llm` | `{"enabled":false}` | LLM state |

## Limits

- The catalog (prerequisites, transfers, curated steps) covers the common skills in the graph;
  other skills get generic steps.
- Steps point to official docs where a stable link exists; most are described, not linked.
- Single process, single user per profile; no authentication (it runs locally).
