# plugin-command

The `command` check verb: runs a shell command where the check runs, as the check's `run_as`, and
reports its exit status, stdout and stderr. The runner compares them with what the check expects.

## What it provides

- `verb:command` — takes one shell command. The check passes when the exit status is 0, or the
  `exit_status` the check names, and stdout and stderr match what it expects of them. A command that
  cannot run, or that still runs at the check's `timeout`, is an error, never a result.

## Use it

The verb is built into charly, so a check in a candy or a deployment names only the command:

```yaml
- check: the service answers on its port
  command: curl -fsS http://127.0.0.1:8080/health
  stdout: {contains: ok}
```

Full reference: https://opencharly.ai/reference/plugin/github-com-opencharly-plugin-command/plugin-command/

## OpenCharly

**The hive coding tool for you and your agents.**

- Documentation: https://opencharly.ai
- Development happens in the [opencharly/opencharly](https://github.com/opencharly/opencharly) umbrella: its README is the development setup, its `AGENTS.md` is the rulebook.
- Issues: file them in this repository, through the org issue form.
