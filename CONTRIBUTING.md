# Contributing

Thanks for looking. This is a small lab, so the bar is: keep it readable and keep every check green.

## Setup
- Docker Desktop, Git Bash (on Windows) or any POSIX shell, and `git clone --recurse-submodules`.
- Nothing else is required on the host: Go runs in `golang:1.23`, and Foundry, Halmos and Slither run in the `tools/` image that the scripts build on first use.

## Workflow
1. `scripts/dev-up.sh` starts five nodes, Prometheus and Grafana and deploys the contracts.
2. Make the change with a test next to it (Go `_test.go`, Foundry `.t.sol`, or a `check_` function for Halmos).
3. `scripts/test-all.sh` runs every layer; `SKIP_CHAIN=1` skips the ones that need the running chain.
4. Open a pull request with the template filled in. CI runs build, vet, gofmt, unit tests, forge tests and fuzzing, the gas diff, Halmos, Slither, shellcheck and `terraform validate`.

## Review checklist
- Consensus: does every honest node still decide the same id? Is the change covered by the drills?
- Execution: same input block gives the same state root on two executors (`exec_test.go`).
- Contracts: both vaults still pass `VaultTest`, and the gas diff shows no regression (`↑ 0`).
- No secrets, keys or chain data committed; generated keys live in `.local/`.

## Style
- Go: `gofmt`, small packages, structured JSON logs via `log/slog`.
- Solidity: `forge fmt`, custom errors in new code, NatSpec on external functions.
- Commits: Conventional Commits (`feat:`, `fix:`, `test:`, `docs:`, `infra:`, `chore:`).
