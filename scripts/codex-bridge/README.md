# Codex bridge: generate on the Mac, test on the LAN host

Used on 23 December 2026. Synthetic data only; the test host is a throwaway machine, never production.

| File | Where it runs | What it does |
|---|---|---|
| `mcodex` | Mac | `mcodex <name> <prompt-file> [minutes] [model]` creates a git worktree `~/code/vwt/<name>` from `origin/main` and runs Codex CLI there (the owner's own Codex login, so the owner's usage limit is the one that moves). Codex never runs git write commands; the orchestrator commits and pushes. |
| `vq` | Mac | `vq [go-test-regex] [e2e-file] [pattern]` from inside a worktree: rsyncs it to the test host and runs `vq.sh` there over SSH (about 40-120 s). |
| `vq.sh` | Test host (`~/vq.sh`) | Starts a throwaway PostgreSQL, runs `go vet`, `go build`, the targeted Go tests, the web build and `tsc`, and optionally one browser test file against a demo server on a spare port. |
| `vt.sh` | Test host (`~/vt.sh`) | `vt.sh origin/codex/<branch>`: fresh worktree + fresh PostgreSQL + the full `scripts/check.sh`. A branch reaches `main` only when this exits 0. |

Assumptions: SSH alias `casaos` for the test host, Node via nvm and an embedded PostgreSQL under `~/pgwork` there (paths are in the scripts). Adjust them for another host. Rules for the generated code are in `docs/codex/GUIDELINES.md`.
