# Work log

Record the decisions that shaped your solution, and why you made them. Pick real choices you had to weigh, not every small step. Judges and reviewers read this alongside your code, demo and agent files.

Keep it short: a few lines per field is enough. Don't put your name or other personal details in this file.

## Linking decisions to your git history

Every decision must be traceable in your commits. Follow these three rules:

1. **Give each decision an ID**: `D1`, `D2`, `D3`, and so on, in the order you make them.
2. **Log it when you make it.** Add the entry to this file in the same commit as the first code that carries the decision out, or in an earlier commit. Don't write the log at the end.
3. **Tag every commit that carries the decision out** with a trailer on the last line of the commit message:

   ```
   Add retry wrapper for outbound HTTP calls

   Decision: D4
   ```

   A commit that carries out more than one decision gets one trailer line per decision.

Don't squash, rebase or force-push your history, because that removes the link between this log and your code.

Check your links before you submit:

```
git log --grep="Decision: D4" --oneline
git log --oneline -- .worklog/README.md
```

The first command should list the commits for that decision. The second should show this file growing over the five days, not appearing in one commit at the end.

## About your build

| | |
|---|---|
| Stack you built in | Go |
| Interface (API, CLI, UI, other) | HTTP JSON API plus a server-rendered web UI |
| Coding agent(s) and model(s) | Claude (Claude Opus 5.5) |
| LLM used in the agent feature | Claude, via the Anthropic API |
| Extensions built, if any | |

## Decisions

Copy the block below once per decision.

### D1. Go, standard library first, one HTTP service with a server-rendered UI

- **When:** day 1
- **Area:** architecture
- **Context:** I had to pick one stack from my assigned tier and decide the overall shape of the
  service before writing code. Judges score how idiomatic the code is, and the demo must show all
  five capabilities on screen.
- **Options considered:** a CLI only; a JSON API plus a separate JS frontend; one Go HTTP service
  with a JSON API and server-rendered pages (`html/template` + htmx). For the server: a framework
  (Gin, Echo, chi) or the standard library `net/http`, whose router handles methods and path
  values since Go 1.22.
- **Choice:** Go. One binary, `cmd/pathfinder`, with domain packages under `internal/`. Standard
  library `net/http` routing, `log/slog`, `context` timeouts and graceful shutdown. The UI is
  server-rendered so there is no JS build. The skill graph is validated at load time (unique IDs,
  known parents, no cycles) so the rest of the code can trust it.
- **Why:** the standard library is what idiomatic Go looks like today, and it keeps dependencies
  close to zero. A web UI shows better in a 3-minute video than a CLI. Trade-off: hand-written
  routing and JSON helpers instead of framework conveniences, and a less fancy UI than a React app.
- **Agent's role:** I asked the agent to read the challenge and propose concepts and an architecture.
  I chose Go and the "Pathfinder" concept (20-minute steps, skip what you already know, an agent
  that argues about step order) and added importing skills from a CV, portfolio or LinkedIn PDF.
  The agent then wrote the skeleton, the skill graph loader and table-driven tests.
- **Commits:** `2d1f097`
- **Looking back:**

### D2. Store profiles in one JSON file, not a database

- **When:** day 2
- **Area:** data
- **Context:** profiles (skills, goal, gap edits, progress) need to survive a restart. The data
  set is tiny: a few profiles, each a few KB.
- **Options considered:** SQLite through `modernc.org/sqlite`; PostgreSQL in Docker; one JSON
  file kept in memory and rewritten on every change.
- **Choice:** a `FileStore` that keeps profiles in a map behind a `sync.RWMutex` and writes the
  whole file atomically (temp file + rename). Changes go through `Update(id, fn)`, which runs the
  read-modify-write under one lock, so concurrent requests cannot lose each other's edits. The
  HTTP layer depends on a small `ProfileStore` interface, not on the file store.
- **Why:** zero dependencies and zero setup for whoever runs it (`go run` and done), and the data
  is readable when debugging. Trade-off: it does not scale past one process or large data, which
  this service does not need. The interface leaves room to swap in SQLite later.
- **Agent's role:** the agent proposed SQLite first, as in the original plan. The sandbox could not
  reach the Go module proxy, which pushed the choice towards no dependencies; I agreed that suits
  the "standard library first" rule. The agent wrote the store with a concurrency test (20
  parallel updates, none lost) that runs under `-race`.
- **Commits:** see `git log --grep="Decision: D2"`
- **Looking back:**

### D3. Gap analysis from a hand-written catalog: prerequisites and "you already know it" transfers

- **When:** day 2
- **Area:** architecture, data
- **Context:** `skills.json` only has parent links (React.js → JavaScript). It says nothing about
  what must be learned first, or which known skills make a new one cheaper. The gap analysis
  needs both, and "tell me what to skip because I know it from another language" was a key idea.
- **Options considered:** use parent links as prerequisites; ask the LLM for prerequisites on
  every request; a hand-written catalog in Go (roles, hard prerequisites, transfer rules, step
  templates) checked against `skills.json` at startup.
- **Choice:** the catalog in `internal/catalog`. Every skill name in it is resolved at startup, so a
  typo fails tests instead of a request. Prerequisites are checked for cycles. The gap has five
  statuses: have, skip (covered by a known skill), fast-track (learn only the differences),
  brush-up (level 1–2) and missing. Unmet prerequisites are pulled in recursively and say what
  needs them. Manual additions and removals are kept on the profile, and a removed skill does not
  drag in its prerequisites.
- **Why:** parent links are taxonomy, not order (Azure's parent is DevOps). Asking the LLM every
  time is slow, costs money and is not testable. Hand-written rules are deterministic and testable,
  and they are also the fallback when the LLM is down. Trade-off: the catalog covers only part of
  the graph, so rare skills get generic steps.
- **Agent's role:** the agent drafted the catalog data and the analysis with table-driven tests,
  including a Laravel developer moving to Go. A test caught a bug in mention detection ("Go" vs
  "golang" order) that was fixed before committing.
- **Commits:** see `git log --grep="Decision: D3"`
- **Looking back:**

### D4. Paths are a dependency graph of steps with stable IDs; progress is keyed by step ID

- **When:** day 3
- **Area:** architecture
- **Context:** the progress check has to say when a step is done, what comes next, and what happens
  if the path changes. Paths change often: the goal changes, a skill is added or removed, or the
  developer argues for another order. Missed days must not turn into a backlog.
- **Options considered:** store the generated path and progress as a step index; store the path
  as a snapshot and patch it; rebuild the path every time from the profile and key progress by a
  stable step ID (`skill-slug/step-key`).
- **Choice:** rebuild every time. Steps within a skill form a chain; a skill's first step depends
  on the last step of each prerequisite on the path. Order comes from a topological sort that
  picks the next ready step by custom order, then prerequisite depth, then goal order. A custom
  order pulls a step's dependencies forward with it, so "Docker before Go" also moves Linux.
  `Compare` explains a change (added, dropped, finished steps kept or lost, new next step).
  `Track` gives today's session within the daily budget; after two or more days off it adds a
  five-minute recap and moves the finish date, never a catch-up pile.
- **Why:** nothing to keep in sync, so a rebuilt path can never disagree with the profile. Stable
  IDs mean finished steps stay finished when the path changes, even between full and fast-track
  steps that share a key. Trade-off: a step whose key changes loses its "done" mark.
- **Agent's role:** the agent wrote the ordering, progress and diff code with tests for a fresh
  start, a missed day, a long break and a goal change. The first version of custom ordering failed
  its own test (Docker could not move ahead of Go because Linux stayed behind); the fix is the
  dependency pull-forward.
- **Commits:** see `git log --grep="Decision: D4"`
- **Looking back:**

## Anything else

Optional: known limitations, shortcuts you took because of the five-day window, or what you'd build next.
