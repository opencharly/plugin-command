# DESIGN.md — plugin-command: the verb `command`

The umbrella `DESIGN.md` holds the laws and the rules general to every word. This file holds the design of
the `command` check verb, which this repository serves. Its rules have ids of their own, `D-COMMAND-<n>`.

**D-COMMAND-1 The `command` check verb runs a shell command where the check runs, as the check's `run_as`,
and reports its exit status, `stdout` and `stderr`.** The check passes when the exit status is 0, or the
`exit_status` the check names, and stdout and stderr match what it expects of them. A shell that cannot
start, or a command that still runs at the check's `timeout` (60 seconds unless the check says otherwise),
is an error, never a result. A program the shell does not find is a result: exit status 127. The verb needs
the venue's shell, in which the command runs.

**D-COMMAND-2 `run_as` is the user the command runs as; without it, that is the user the box or the
machine is set up for.** `stdout` and `stderr` take a text, or a comparison such as `contains`, `equals` or
`matches`.

**D-COMMAND-3 The command is one text.** `charly box validate` refuses a check that is written wrongly
without running it, such as `command: {run: id}`.

## Shapes

`schema/command.cue` holds `#CommandCheck` (a text) and `#CommandAccess` (`["exec"]`).
