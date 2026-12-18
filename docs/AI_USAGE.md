# AI usage

Claude Code wrote most of this repository from `CLAUDE.md` and `SPECS.md`: the Go node, the contracts and tests, the Terraform, the scripts and these docs.

How the output was checked:
- Every layer runs, not just compiles: Go unit tests, `forge test` and 10,000-run fuzzing, the gas diff, Halmos, Slither, a fork test against the running chain, and the five-node finality and crash drills (`scripts/test-all.sh`). The same checks run in CI.
- The go-ethereum and Foundry integration was verified against the library source and real client behaviour rather than memory: alloy rejected receipts with `logs: null` and legacy receipts without `type`, and both were fixed after reading the client errors (`docs/geth-notes.md`).
- Where a tool could not do what was planned (Halmos on 256-bit division, Slither on a library-call form, `forge script` on a Windows bind mount) the limit and the workaround are written in `docs/DECISIONS.md`, not hidden.
- Proof files are produced by scripts (`scripts/capture-proof.sh`), so each claim in `docs/PORTFOLIO.md` points at output that can be re-run.
