module github.com/Ne0nd0g/merlin-cli

go 1.27.5

require (
	github.com/Ne0nd0g/merlin-message v1.5.0
	github.com/chzyer/readline v1.5.1
	github.com/fatih/color v1.19.0
	github.com/google/uuid v1.6.0
	github.com/mattn/go-shellwords v1.0.16
	github.com/olekukonko/tablewriter v0.0.5
	google.golang.org/grpc v1.86.0 // pinned <1.84: v1.84.0 regressed GO-2026-6443; next stable fix is v1.85.x
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/mattn/go-colorable v0.1.15 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mattn/go-runewidth v0.0.30 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260928230214-8a89bd6388cc // indirect
)
