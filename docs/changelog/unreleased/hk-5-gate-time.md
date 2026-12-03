### Added

- `task validate` (and `task validate:unleased`, which CI runs) now ends with a time report in its log: each step's wall seconds, start and exit, the 25 slowest test packages of each go test step, and every test that took 30 s or more (`scripts/gate-time.sh`). The go test steps run with `-json` rendered back to go test's own output, so a red run reads as before; nothing about what runs or what passes changes, and nothing is written into the repository.
