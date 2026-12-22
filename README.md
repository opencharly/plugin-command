# plugin-command

The `command` check verb of [charly](https://github.com/opencharly/charly): it runs a shell command
and reports its exit status, stdout and stderr. charly compares them with what the check expects.

## Use it

The verb is built into charly, so a check in a candy or a deployment needs nothing but the
command:

```yaml
- check: the service answers on its port
  command: curl -fsS http://127.0.0.1:8080/health
  stdout: {contains: ok}
```

The command runs in the box or deployment that is checked, and passes when its exit status is 0. A
command that cannot run, or that is still running at the check's `timeout`, is an error, never a
result.

| To | Write on the check |
|---|---|
| run it as another user | `run_as: postgres` |
| run it on the host | `on: {host: {}}` |
| expect another exit status | `exit_status: 3` |

## Where things are

`candy/plugin-command/` holds the Go module: `plugin.go` is the verb, `schema/command.cue` its input,
and `params/` the Go type generated from it. [AGENTS.md](AGENTS.md) says how to work here.
