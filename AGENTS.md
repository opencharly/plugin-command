# plugin-command — agent rules

> The org rulebook is the umbrella [`AGENTS.md`](https://github.com/opencharly/opencharly/blob/main/AGENTS.md)
> (opencharly/opencharly). It governs this repo. This file adds the rules only this repo has; read
> the org rulebook first. The D-numbers are rows of the umbrella's
> [`DESIGN.md`](https://github.com/opencharly/opencharly/blob/main/DESIGN.md).

## C0 for this repo

- `/charly-internals:plugin` — before any change to the verb or its manifest.
- `/charly-internals:go` — before any change to Go code or to `schema/command.cue`.
- `/charly-check:check` — before a check is written or run.

## The verb starts no process

*Enforces: C3 (D-VENUE-5).* **When:** you change how a command runs. **Do:** ask core for `exec`,
because core knows the place the check runs in. Built into charly or
started as a process of its own (then with an empty environment), the plugin is not in that place, so
a shell it started would be in the wrong one, whatever its path. **Done when:**
`TestThePluginRunsACommandInTheVenue` passes; it starts the plugin as core does and reads what the
plugin asks for. *Detail:* `/charly-internals:plugin`.

## The schema is the one source of the input

*Enforces: C4 (D-SCH-3).* **When:** you add, change or remove a field of the input; the next rule says
which fields it may have. **Do:** in `candy/plugin-command/`, edit `schema/command.cue` and run
`go test -run TestTheGoTypeIsGeneratedFromTheSchema . -update`, which writes
`params/cue_types_gen.go`. **Done when:** the same test passes without `-update`. *Detail:*
`/charly-internals:go`.

## The check's own fields stay out of the schema

*Enforces: C4 (D-VERB-3).* **When:** you want to add a field to the verb. **Do:** leave out `id`,
`on`, `run_as`, `timeout`, `exit_status`, `stdout` and `stderr`: they are `spec`'s, the same for
every verb. A field that is the verb's own is also named in
`TestTheSchemaTakesACommandAndNothingElse`, which lists every field of the input. **Done when:** that
test passes. *Detail:* `/charly-check:check`.

## The gate

Before a push, run the commands of every class the change has: the Go ones in
`candy/plugin-command/`, the Go module, and `charly box validate` in this repository's root.

| Change class | Command |
|---|---|
| Go code or the schema | `go vet ./...`, `golangci-lint run ./...`, `go test -race ./...` |
| A `charly.yml` | `charly box validate` |

## Where things are documented

- `README.md` — what the verb does and how a check uses it.
- `candy/plugin-command/schema/command.cue` — the input the verb takes.
