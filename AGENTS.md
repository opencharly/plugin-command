# AGENTS.md — plugin-command

The rulebook is [`AGENTS.md`](https://github.com/opencharly/opencharly/blob/main/AGENTS.md) of the
umbrella, and the D-numbers are rows of its
[`DESIGN.md`](https://github.com/opencharly/opencharly/blob/main/DESIGN.md). This file adds what
holds in this repository alone.

- **The verb starts no process.** It asks core for `exec` (D-VENUE-5), because core knows the place
  the check runs in. The plugin's own process has an empty environment, so a shell started there is
  not found, and would be in the wrong place. **Done when:** `TestThePluginRunsACommandInTheVenue`
  passes; it starts the plugin as core does and reads what the plugin asks for.
- **`schema/command.cue` is the one source of the input,** and `params/cue_types_gen.go` is generated
  from it. After a change, `TestTheGoTypeIsGeneratedFromTheSchema` fails and prints the new file:
  write that text to `params/cue_types_gen.go` and run `gofmt -w` on it. **Done when:** the test
  passes.
- **The check's own fields stay out of the schema:** `id`, `on`, `run_as`, `timeout`, `exit_status`,
  `stdout` and `stderr` are `spec`'s, the same for every verb (D-VERB-3).

Before a push, run `go vet ./...`, `golangci-lint run ./...` and `go test ./...` in
`candy/plugin-command/`, the Go module, and `charly box validate` in this repository's root.
