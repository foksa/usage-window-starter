// Its own module, so the app's `go test ./...` at the repo root skips this prototype.
module ebuiexperiment

go 1.26.0

require electrobun v0.0.0

replace electrobun => ./.hutch/devkit/go-sdk
