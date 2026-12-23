# plugin-command

The `command` check verb: runs a shell command where the check runs, as the check's `run_as`, and
reports its exit status, stdout and stderr. Core compares them with what the check expects.

## What it provides

- `verb:command` — takes one shell command. The check passes when the exit status is 0, or the
  `exit_status` the check names, and stdout and stderr match what it expects of them. A shell that
  cannot start, or a command that still runs at the check's `timeout` (60 seconds unless the check says
  otherwise), is an error, never a result. A program the shell does not find is a result: exit status 127.

## Use it

The verb is built into charly, so a check in a candy or a deployment names only the command:

```yaml
- check: the service answers on its port
  command: curl -fsS http://127.0.0.1:8080/health
  stdout: {contains: ok}

- check: there is no user guest
  command: id -u guest
  exit_status: 1
  run_as: root
```

- `run_as` is the user the command runs as. Without it, that is the user the box or the machine is set up
  for.
- `stdout` and `stderr` take a text, or a comparison such as `contains`, `equals` or `matches`.
- `charly box validate`, in the root of the project, finds a check that is written wrongly without running
  it. It refuses, for example, `command: {run: id}`: the command is a text.

Full reference: https://opencharly.ai/reference/plugin/github-com-opencharly-plugin-command/plugin-command/

## OpenCharly

**The hive coding tool for you and your agents.**

- Documentation: https://opencharly.ai
- Development happens in the [opencharly/opencharly](https://github.com/opencharly/opencharly) umbrella: its README is the development setup, its `AGENTS.md` is the rulebook.
- Issues: file them in this repository, through the org issue form.
