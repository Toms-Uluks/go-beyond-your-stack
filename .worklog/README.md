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
- **Commits:** filled in after the first commit
- **Looking back:**

## Anything else

Optional: known limitations, shortcuts you took because of the five-day window, or what you'd build next.
