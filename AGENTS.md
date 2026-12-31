# plugin-command — agent rules

> The org rulebook is the umbrella [`AGENTS.md`](https://github.com/opencharly/opencharly/blob/main/AGENTS.md)
> (opencharly/opencharly). It governs this repo. This file adds the rules only this repo has; read
> the org rulebook first. The D-numbers are rows of the umbrella's
> [`DESIGN.md`](https://github.com/opencharly/opencharly/blob/main/DESIGN.md), and the `command` word's of this repository's
> [`DESIGN.md`](DESIGN.md).

## C0 for this repo

- `/charly-internals:plugin` — before any change to the verb or its manifest.
- `/charly-internals:go` — before any change to Go code or to `schema/command.cue`.
- `/charly-check:check` — before a check is written or run.

## The verb starts no process

*Enforces: C3 (D-COMMAND-1).* **When:** you change how a command runs. **Do:** ask core for `exec`,
because core knows the place the check runs in. Built into charly or started as a process of its own
(then with an empty environment), the plugin itself is not in that place, and neither is any shell
it starts. **Done when:** `TestThePluginRunsACommandInTheVenue` passes; it starts the plugin as core
does and reads what the plugin asks for. *Detail:* `/charly-internals:plugin`.

## The schema is the one source of the input

*Enforces: C4 (D-COMMAND-1, D-COMMAND-2).* **When:** you change what a check may write under `command`.
**Do:** edit `#CommandCheck` in `schema/command.cue` and run `go test ./params -update`, which writes
`params/cue_types_gen.go`. `#CommandCheck` describes the value under the word, never the word as a key, and
none of the check's own fields, such as `run_as`, `timeout` and `stdout`: they are `spec`'s, the same for
every verb. **Done when:** `TestTheSchemaTakesACommandAndNothingElse` has a case for the change, and
`go test ./...` passes without `-update`. *Detail:* `/charly-internals:go`, `/charly-check:check`.

## The gate

Before a push, run the commands of every class the change has, in this repository's root.

| Change class | Command |
|---|---|
| Go code or the schema | `go vet ./...`, `golangci-lint run ./...`, `go test -race ./...` |
| A `charly.yml` | `charly box validate` |

## Where things are documented

- `README.md` — what the verb does and how a check uses it.
- `schema/command.cue` — the input the verb takes.
