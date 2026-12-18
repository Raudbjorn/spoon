# Spoon experiments

This directory holds historical and research code, not production code. It stays
in the root module so `go test ./...` keeps compiling and testing it. That lets
these packages import `internal/` packages and build against the patched
`vendor/` tree.

The production implementation lives under `internal/`. Experiment outputs and
model/vector artifacts are not part of the runtime contract. The tests here are
hermetic. Running an experiment end to end needs its own data and any external
services it names.
