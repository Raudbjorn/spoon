# Spoon experiments

This directory is a historical/research submodule, not production code. It is
excluded from the root module's `go test ./...` and IDE package graph by the
nested `go.mod`.

The production implementation lives under `internal/`. Experiment outputs and
model/vector artifacts are not part of the runtime contract. Run an experiment
from this directory only when its own dependencies and external services are
available; the main repository's hermetic test gate does not depend on them.
