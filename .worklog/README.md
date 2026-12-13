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
| Extensions built, if any | Skill import from CV text, PDF (incl. LinkedIn export) and portfolio URL with review; "simulate outage" switch; demo clock for missed days; JSON API alongside the UI; CI workflow |

## Decisions

Copy the block below once per decision.

### D1. Go, standard library first, one HTTP service with a server-rendered UI

- **When:** day 1
- **Area:** architecture
- **Context:** I had to pick one stack from my assigned tier and decide the overall shape of the service before writing code. Judges score how idiomatic the code is, and the demo must show all five capabilities on screen.
- **Options considered:** a CLI only; a JSON API plus a separate JS frontend; one Go HTTP service with a JSON API and server-rendered pages (`html/template` + htmx). For the server: a framework (Gin, Echo, chi) or the standard library `net/http`, whose router handles methods and path values since Go 1.22.
- **Choice:** Go. One binary, `cmd/pathfinder`, with domain packages under `internal/`. Standard library `net/http` routing, `log/slog`, `context` timeouts and graceful shutdown. The UI is server-rendered so there is no JS build. The skill graph is validated at load time (unique IDs, known parents, no cycles) so the rest of the code can trust it.
- **Why:** the standard library is what idiomatic Go looks like today, and it keeps dependencies close to zero. A web UI shows better in a 3-minute video than a CLI. Trade-off: hand-written routing and JSON helpers instead of framework conveniences, and a less fancy UI than a React app.
- **Agent's role:** I asked the agent to read the challenge and propose concepts and an architecture. I chose Go and the "Pathfinder" concept (20-minute steps, skip what you already know, an agent that argues about step order) and added importing skills from a CV, portfolio or LinkedIn PDF. The agent then wrote the skeleton, the skill graph loader and table-driven tests.
- **Commits:** `2d1f097`
- **Looking back:**

### D2. Store profiles in one JSON file, not a database

- **When:** day 2
- **Area:** data
- **Context:** profiles (skills, goal, gap edits, progress) need to survive a restart. The data set is tiny: a few profiles, each a few KB.
- **Options considered:** SQLite through `modernc.org/sqlite`; PostgreSQL in Docker; one JSON file kept in memory and rewritten on every change.
- **Choice:** a `FileStore` that keeps profiles in a map behind a `sync.RWMutex` and writes the whole file atomically (temp file + rename). Changes go through `Update(id, fn)`, which runs the read-modify-write under one lock, so concurrent requests cannot lose each other's edits. The HTTP layer depends on a small `ProfileStore` interface, not on the file store.
- **Why:** zero dependencies and zero setup for whoever runs it (`go run` and done), and the data is readable when debugging. Trade-off: it does not scale past one process or large data, which this service does not need. The interface leaves room to swap in SQLite later.
- **Agent's role:** the agent proposed SQLite first, as in the original plan. The sandbox could not reach the Go module proxy, which pushed the choice towards no dependencies; I agreed that suits the "standard library first" rule. The agent wrote the store with a concurrency test (20 parallel updates, none lost) that runs under `-race`.
- **Commits:** `2ea2a5e`
- **Looking back:**

### D3. Gap analysis from a hand-written catalog: prerequisites and "you already know it" transfers

- **When:** day 2
- **Area:** architecture, data
- **Context:** `skills.json` only has parent links (React.js → JavaScript). It says nothing about what must be learned first, or which known skills make a new one cheaper. The gap analysis needs both, and "tell me what to skip because I know it from another language" was a key idea.
- **Options considered:** use parent links as prerequisites; ask the LLM for prerequisites on every request; a hand-written catalog in Go (roles, hard prerequisites, transfer rules, step templates) checked against `skills.json` at startup.
- **Choice:** the catalog in `internal/catalog`. Every skill name in it is resolved at startup, so a typo fails tests instead of a request. Prerequisites are checked for cycles. The gap has five statuses: have, skip (covered by a known skill), fast-track (learn only the differences), brush-up (level 1–2) and missing. Unmet prerequisites are pulled in recursively and say what needs them. Manual additions and removals are kept on the profile, and a removed skill does not drag in its prerequisites.
- **Why:** parent links are taxonomy, not order (Azure's parent is DevOps). Asking the LLM every time is slow, costs money and is not testable. Hand-written rules are deterministic and testable, and they are also the fallback when the LLM is down. Trade-off: the catalog covers only part of the graph, so rare skills get generic steps.
- **Agent's role:** the agent drafted the catalog data and the analysis with table-driven tests, including a Laravel developer moving to Go. A test caught a bug in mention detection ("Go" vs "golang" order) that was fixed before committing.
- **Commits:** `010c163`
- **Looking back:**

### D4. Paths are a dependency graph of steps with stable IDs; progress is keyed by step ID

- **When:** day 3
- **Area:** architecture
- **Context:** the progress check has to say when a step is done, what comes next, and what happens if the path changes. Paths change often: the goal changes, a skill is added or removed, or the developer argues for another order. Missed days must not turn into a backlog.
- **Options considered:** store the generated path and progress as a step index; store the path as a snapshot and patch it; rebuild the path every time from the profile and key progress by a stable step ID (`skill-slug/step-key`).
- **Choice:** rebuild every time. Steps within a skill form a chain; a skill's first step depends on the last step of each prerequisite on the path. Order comes from a topological sort that picks the next ready step by custom order, then prerequisite depth, then goal order. A custom order pulls a step's dependencies forward with it, so "Docker before Go" also moves Linux. `Compare` explains a change (added, dropped, finished steps kept or lost, new next step). `Track` gives today's session within the daily budget; after two or more days off it adds a five-minute recap and moves the finish date, never a catch-up pile.
- **Why:** nothing to keep in sync, so a rebuilt path can never disagree with the profile. Stable IDs mean finished steps stay finished when the path changes, even between full and fast-track steps that share a key. Trade-off: a step whose key changes loses its "done" mark.
- **Agent's role:** the agent wrote the ordering, progress and diff code with tests for a fresh start, a missed day, a long break and a goal change. The first version of custom ordering failed its own test (Docker could not move ahead of Go because Linux stayed behind); the fix is the dependency pull-forward.
- **Commits:** `37a60b1`
- **Looking back:**

### D5. One Advisor interface, Claude over plain net/http, a rule-based twin, and a Fallback wrapper

- **When:** day 4
- **Area:** agent setup
- **Context:** judges score how well the agent feature works, including when an LLM call fails. The agent does three jobs: turn a free-text goal into skills, read a CV for skills, and argue about step order.
- **Options considered:** call the LLM inline in handlers with retries; the official Go SDK; a small `Advisor` interface with two implementations (Claude and Rules) behind a `Fallback` wrapper, calling the Messages API with `net/http`.
- **Choice:** the interface. `Fallback` runs Claude with a `context` timeout and answers from Rules on any error, timeout or invalid output, recording why (`meta.fallback_reason`) so the UI can say "answered by rules: LLM timed out". It has an on/off switch to demo an outage live. Claude's output is never trusted: skill names are resolved against `skills.json` (unknown ones become "unmapped"), levels and years are clamped, and malformed JSON is an error that triggers the fallback. CV text is wrapped as data and the prompt says to ignore instructions inside it.
- **Why:** the app keeps working with no key, no network or a misbehaving model, and every failure mode is testable with a fake Anthropic server (`httptest`). No SDK: the Go module proxy was unreachable, and one POST endpoint does not justify a dependency. Trade-off: no streaming, and retries are replaced by the fallback.
- **Agent's role:** the agent wrote both implementations and tests for timeout, HTTP 529, non-JSON replies, an off-path move, a switched-off LLM and a missing key.
- **Commits:** `3d154ec`, `0b5ffd3`
- **Looking back:**

### D6. The arguer: the LLM argues, code decides what is possible

- **When:** day 4
- **Area:** agent setup
- **Context:** "an agent that argues with you about the order of the steps". An LLM is good at the argument (is this order wise for this developer?) but can't be trusted to respect prerequisites.
- **Options considered:** let the LLM return a whole new step order; let it only give advice in prose; let it return a verdict plus one structured move ("skill X before skill Y") that code evaluates.
- **Choice:** the structured move. Code checks it against the prerequisite graph. A move that breaks a hard prerequisite is refused with the chain ("Kubernetes builds directly on Docker"), even if the model said yes, and the reply says the check overruled the model. A move that is possible but unwise can be rejected by the model; the developer may still apply it. Accepted moves pull prerequisites forward and say so ("Linux and Docker move up too").
- **Why:** it uses the LLM for judgement and code for facts, so the path can never become impossible. The rule-based arguer handles the same moves without opinions, so arguing still works offline. Trade-off: the arguer handles one move per message.
- **Agent's role:** the agent wrote this with tests where the fake model wrongly accepts an impossible order. One test expectation was wrong ("start with Kubernetes" is possible once prerequisites move too); the behaviour was right and the test was fixed.
- **Commits:** `3d154ec`, `0b5ffd3`
- **Looking back:**

### D7. Import skills from a CV, a LinkedIn PDF or a portfolio URL, always behind a review step

- **When:** day 4
- **Area:** interface, security
- **Context:** typing in every skill is tedious. I wanted the agent to read a CV, a LinkedIn profile or a portfolio site. LinkedIn profiles sit behind a login, and its terms forbid scraping.
- **Options considered:** scrape LinkedIn by URL; accept only pasted text; accept pasted text, a PDF upload (CV or LinkedIn's own "Save to PDF" export) and a portfolio URL, with the agent's results shown for review before anything is saved.
- **Choice:** the last one. PDFs go to Claude as a document block (no PDF library); without the LLM, the app says to paste the text instead. Portfolio pages are fetched by an SSRF-safe fetcher: http(s) only, no credentials in URLs, the private/loopback/link-local/CGNAT check runs on the dialled IP (so redirects and DNS tricks are covered), proxies off, 10s and 2 MB caps, HTML or text only. Import endpoints only return suggestions; saving goes through the normal skills endpoint after the developer reviews them. Raw documents are never stored.
- **Why:** the review step means a wrong or manipulated extraction (prompt injection in a CV) can't quietly change the profile. Fetching URLs server-side is the classic SSRF hole, so it is closed at the dial level, not by checking the hostname. Trade-off: no scanned-image PDFs without the LLM, and pages built with JavaScript come back thin.
- **Agent's role:** I suggested the LinkedIn/CV/portfolio import; the agent pointed out that LinkedIn needs the PDF export, not a URL, and wrote the fetcher with tests for private addresses (including the cloud metadata IP), redirects loops, size and content type.
- **Commits:** `9b4a153`
- **Looking back:**

### D8. Server-rendered UI with html/template and htmx, embedded in the binary

- **When:** day 5
- **Area:** interface
- **Context:** the demo has to show all five capabilities on screen in three minutes, and the failure handling of the agent. A JSON API alone is hard to watch.
- **Options considered:** a React or Vue frontend calling the JSON API; plain server-rendered pages with full reloads; server-rendered pages with htmx swapping parts in place.
- **Choice:** `html/template` pages with htmx 2 (embedded with `go:embed`, so the app works offline and ships as one binary). Every form posts to a real URL and redirects without JavaScript; htmx only makes it faster. The UI and the JSON API call the same `app.Service`. The board is numbered 1–6 to match the capabilities in the brief. The agent badge in the header shows Claude or rules and has a "Simulate outage" switch; every agent answer shows whether Claude or rules wrote it and why. Demo controls move the clock forward to show missed days. A same-origin check rejects cross-site form posts.
- **Why:** no second toolchain, no JS build, and the templates are checked by tests (they are parsed at startup and each flow is driven through the real handlers). Trade-off: less interactivity than a SPA (no drag-and-drop reordering; arguing is how you reorder).
- **Agent's role:** the agent built the UI and then checked it with Playwright screenshots against a fake Anthropic server. That caught two layout bugs (a form inside a paragraph, misaligned buttons) and a clumsy generic step title ("Install Linux"), fixed with curated Linux steps.
- **Commits:** `77d1b30`
- **Looking back:**

### D9. The daily time budget belongs to the goal, not the skill profile

- **When:** day 5
- **Area:** interface, product
- **Context:** the "minutes a day" control sat in section 1 (Skill profile), next to what the developer already knows. But the budget isn't something you have, it's something you commit to: the pace you're striving for.
- **Options considered:** leave it in the profile; move it into section 2 (Goal) as part of what you're aiming for; also move the field into the `Goal` struct in the data model.
- **Choice:** move the control into the Goal card ("Time you'll commit: 20 min a day"), under the goal statement. The stored field stays `Profile.MinutesPerDay`, so the JSON API (`PUT /api/profiles/{id}/minutes`) and existing data are unchanged.
- **Why:** a goal is a destination plus a pace; together they give the finish date in section 4. Keeping the data model as it was avoids a breaking API change for a UI-level regrouping. Trade-off: the API still groups the budget with the profile.
- **Agent's role:** I asked for the move and for this entry. The agent moved the control, added a test that pins the budget to the Goal section (and checks it is gone from the profile), updated the README and checked the card with a screenshot.
- **Commits:** filled in after the commit
- **Looking back:**

## Anything else

- **Built after the deadline.** The hackathon deadline (Wed 9 Dec) passed before this was finished; days 2–5 were done in one sitting on 13 Dec as a portfolio project. The "When" fields follow the plan's day numbers, not calendar days.
- **Known limitations:** the catalog covers common skills only; other skills get generic steps. Pages rendered by JavaScript come back thin when imported by URL. No authentication.
- **Next:** spaced-repetition recaps, a per-step "too hard / too easy" signal that re-sizes steps, and letting the arguer handle several moves in one message.
