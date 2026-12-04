# Pathfinder — learning paths beyond your stack

Hackathon entry for the Proxify "Go beyond your stack" challenge ([brief](CHALLENGE.md)).

Pathfinder takes a developer's current skills and a goal (a role, a project or a new stack) and
returns a personal learning path of short steps (20 minutes or less), skipping what you already
know from another language.

- **Stack:** Go (standard library first)
- **Decision log:** [`.worklog/README.md`](.worklog/README.md)
- **Agent instructions:** [`AGENTS.md`](AGENTS.md)

## Running locally

Requirements: Go 1.24 or newer.

```sh
go run ./cmd/pathfinder            # serves on :8080, reads ./skills.json
go run ./cmd/pathfinder -addr :9000 -skills path/to/skills.json
```

Then try:

```sh
curl localhost:8080/healthz
curl localhost:8080/api/skills
curl localhost:8080/api/skills/113     # Next.js, with its ancestors and children
```

## Development

```sh
go vet ./...
go test ./...
```

## Status

Day 1: skill graph loading and validation, HTTP skeleton. Profiles, gap analysis, learning paths,
progress tracking and the agent feature are next.
