// Package command is the importable, COMPILED-IN host-coupled `command` check verb: run
// a shell command in-container / host-side / backgrounded and assert exit/stdout/stderr.
// CheckVerbProvider ONLY — its run: ACT is the dedicated package-main install-task emitCmd
// branch (`plugin == "command"`), NOT a kit.ProvisionActor. RunVerb needs the live
// kit.CheckContext (Exec under in-container, host os/exec under from_host, AddBackground
// for the fire-and-forget path), so it is COMPILED-IN-ONLY. Relocated out of charly's
// module (formerly charly/plugin/builtins/command + charly/plugin_verb_command.go).
// Matchers via the importable sdk.MatchAll; exit_status/stdout/stderr ride the base #Op.
package command

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/opencharly/plugin-command/candy/plugin-command/params"
	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/spec/proc"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/shellquote"
	"github.com/opencharly/spec/spec"
)

//go:embed schema/*.cue
var schemaFS embed.FS

// NewCheckVerb returns the command verb as a kit.CheckVerbProvider for compiled-in registration.
func NewCheckVerb() kit.CheckVerbProvider { return verb{} }

// NewMeta advertises verb:command (plugin_input #CommandInput) + the embedded CUE schema, via
// sdk.NewMeta — the ONE meta both placements use (compiled-in registerCompiledCheckVerb reads
// it via Describe; cmd/serve serves it out-of-process), so a kit candy has the SAME
// NewCheckVerb()+NewMeta() shape as every pb-provider plugin (R3).
func NewMeta() pb.PluginMetaServer {
	return sdk.NewMeta("2026.176.2800",
		[]sdk.ProvidedCapability{{Class: "verb", Word: "command", InputDef: "#CommandInput", Primary: "command"}},
		schemaFS)
}

type verb struct{}

func (verb) Reserved() string { return "command" }

// maxCapturedStdout bounds the stdout a PASS result stashes in CapturedValue at 1 MiB. A probe
// can emit unbounded output and the result travels the check-run ledger and the out-of-process
// verb wire, so the value is capped. See the return path in RunVerb for why over-cap output is
// truncated visibly rather than silently.
const maxCapturedStdout = 1 << 20

// RunVerb runs the command via the live CheckContext and asserts exit/stdout/stderr.
// in-container (default) via cc.Exec; host-side (from_host / in_container:false) via
// os/exec under ModeLive; background (host-side, fire-and-forget) registers the PID with
// the plan via cc.AddBackground. The command + location flags ride plugin_input; the
// exit/stdout/stderr matchers + timeout stay base #Op (read off op). Mirrors r.runCommand.
func (verb) RunVerb(ctx context.Context, cc kit.CheckContext, op *spec.Op) kit.Result {
	var in params.CommandInput
	kit.DecodeInput(op.PluginInput, &in)

	inContainer := true
	if in.InContainer != nil {
		inContainer = *in.InContainer
	}
	if in.FromHost {
		inContainer = false
	}

	// skip_exit — the author declares that this command reports "the phase ran
	// nothing" with the org's skip code (spec/exitcode: "the phase RAN NOTHING —
	// neither a pass nor a failure"), so the step is SKIPPED instead of failed.
	// The declaration is VALIDATED, not trusted:
	//
	//   - only the org's code is accepted: a step that invented a private code
	//     would make "3" mean two different things across the org;
	//   - a declaration that contradicts the step's own exit_status assertion is
	//     refused rather than silently overriding it — a step cannot both PASS
	//     and SKIP on one exit code;
	//   - a backgrounded command has no exit status to interpret, so a skip code
	//     declared there would be silently inert.
	//
	// The declaration is checked BEFORE the command runs, so an authoring error
	// never runs a probe.
	if in.SkipExit != nil {
		if *in.SkipExit != sdk.CheckSkippedExitCode {
			return kit.Failf("skip_exit=%d is not the org's skip code (%d) — a step declares the org's code, never a private one",
				*in.SkipExit, sdk.CheckSkippedExitCode)
		}
		if op.ExitStatus != nil && *op.ExitStatus == *in.SkipExit {
			return kit.Failf("skip_exit and exit_status both declare %d — the step cannot both PASS and SKIP on one exit code",
				*in.SkipExit)
		}
		if in.Background {
			return kit.Failf("skip_exit with background: true — a backgrounded command has no exit status to interpret")
		}
	}

	// The step's env: modifier (a base #Op field) is applied to the executed
	// command as shell exports. RCA: the field was schema-declared but no executor
	// path ever read it — the command ran with the container's default env, so an
	// env-scoped probe (e.g. OMARCHY_PATH=/tmp/missing-omarchy) silently tested
	// the wrong configuration. Prepend exports so both the in-container and
	// host-side legs see the step env; values are shell-quoted (spec.ShellQuote).
	cmd := in.Command
	if len(op.Env) > 0 {
		cmd = envExports(op.Env) + cmd
	}

	// Background path — host-side only, fire-and-forget. Plan teardown reaps via SIGTERM.
	if in.Background {
		if inContainer {
			return kit.Fail("background: true is host-side only (set in_container: false or from_host: true)")
		}
		if cc.Mode() == kit.ModeBox {
			return kit.Skip("background command not meaningful under charly check box")
		}
		c := exec.Command("sh", "-c", cmd) // not CommandContext — survives ctx cancel
		if err := c.Start(); err != nil {
			return kit.Failf("background start: %v", err)
		}
		cc.AddBackground(c.Process.Pid)
		// Reap asynchronously so a kill: SIGKILL doesn't leave a zombie.
		go func() { _ = c.Wait() }()
		return kit.Passf("backgrounded pid=%d", c.Process.Pid)
	}

	var stdout, stderr string
	var exitCode int
	var err error
	started := time.Now()
	if inContainer {
		stdout, stderr, exitCode, err = cc.Exec().RunCapture(ctx, wrapContainerCommand(asRunAs(cmd, op.RunAs)))
	} else {
		if cc.Mode() == kit.ModeBox {
			return kit.Skip("host-side command not meaningful under charly check box")
		}
		// The host command runs under the D-PROTO-8 stop sequence (proc.Bind): at the step's
		// deadline its process group is asked to stop, gets the grace, and is ended, and the
		// output drain is bounded by the same grace, so a descendant that still holds the
		// output pipes cannot keep the step past its deadline plus its grace.
		c := exec.CommandContext(ctx, "sh", "-c", cmd)
		stdout, stderr, exitCode, err = captureCmd(c, proc.Bind(c, proc.CallGrace).Run)
	}
	elapsed := time.Since(started)
	if err != nil {
		return kit.Failf("execution error: %v", err)
	}
	// A probe the never-hang ceiling killed reports exit=-1 (killed by signal, not an exit status)
	// and/or an expired ctx. Falling through to the ordinary exit-code comparison rendered that as
	// a bare "exit=-1, want 0" — a message that says nothing about WHY, and reads like the command
	// returned a weird status rather than never having finished. Under the 32-bed roster that was
	// the difference between "this probe timed out at the ceiling" and an RCA spent hunting a
	// nonexistent exit code.
	//
	// It stays a FAIL rather than a skip or an infra signal, deliberately. A verb's result carries
	// only pass/fail/skip (kit.Result is spec.CheckVerbResult — the engine-internal
	// DeadlineExceeded flag is json:"-" and never crosses an out-of-process verb's wire), and a
	// killed probe DID NOT demonstrate the property it asserts. Reporting it as a skip would be a
	// fake pass of exactly the class the check skill bans for an unreachable dependency; the honest
	// report is a failure that names its own mechanism.
	if killedByCeiling(ctx, exitCode) {
		return kit.Failf("probe killed by never-hang ceiling after %s (no exit status — the process was signalled, not returned); command: %s",
			elapsed.Round(time.Millisecond), trimPreview(in.Command))
	}

	// The skip code — the ONE channel a step has for saying "the phase ran
	// nothing". A command that exits it neither proved nor disproved its
	// assertion, so the step is SKIPPED: it must mint neither a red nor a green.
	// It is read BEFORE the exit comparison (an exit the author declared as a
	// skip is not a mismatch), and the stdout/stderr matchers do not run for it —
	// a step that ran nothing has no output to assert on.
	//
	// PRECEDENCE, and it is the same one the schema states: the skip wins over
	// expect_non_zero, so a step declaring both means "exit this code → skipped;
	// any other non-zero → passed" (a wildcard narrowed by an exact exception).
	// The exact-code contradiction (skip_exit and exit_status naming the SAME
	// code) is refused above, before the command runs.
	if in.SkipExit != nil && exitCode == *in.SkipExit {
		return kit.Skipf("exit=%d — the step declared this code as 'the phase ran nothing' (skip_exit); it is neither a pass nor a failure", exitCode)
	}

	// expect_non_zero asserts the command FAILED (any non-zero code) and IGNORES
	// exit_status — the two are mutually-exclusive intents (any-non-zero vs
	// exact-code). Otherwise assert the exact code (exit_status, default 0).
	if in.ExpectNonZero {
		if exitCode == 0 {
			return kit.Failf("expected non-zero exit, got 0 (stdout: %s)", trimPreview(stdout))
		}
	} else {
		wantExit := 0
		if op.ExitStatus != nil {
			wantExit = *op.ExitStatus
		}
		if exitCode != wantExit {
			return kit.Failf("exit=%d, want %d (stderr: %s)", exitCode, wantExit, trimPreview(stderr))
		}
	}
	if err := sdk.MatchAll(stdout, op.Stdout); err != nil {
		return kit.Failf("stdout: %v (got: %s)", err, trimPreview(stdout))
	}
	if err := sdk.MatchAll(stderr, op.Stderr); err != nil {
		return kit.Failf("stderr: %v (got: %s)", err, trimPreview(stderr))
	}
	// The captured stdout rides the PASS result as CapturedValue so a downstream step can read
	// this step's output (the workflow-IR `$id.json` / `$id.stdout` hand-off) instead of the verb
	// discarding it once its matchers have run. PASS ONLY: a Failf/Skip return above leaves
	// CapturedValue empty on purpose — a failed step's output was never vouched for, and a
	// consumer that read it would be acting on a value the step itself rejected.
	//
	// Bounded at maxCapturedStdout: over-cap output is truncated and the truncation is NAMED in
	// Message (never silent), because a silently shortened value is a fake the consumer cannot
	// detect. The exit= prefix is preserved so anything keying on it still matches.
	res := kit.Passf("exit=%d", exitCode)
	if len(stdout) > maxCapturedStdout {
		res.CapturedValue = stdout[:maxCapturedStdout]
		res.Message = fmt.Sprintf("exit=%d; stdout truncated to 1MiB of %d bytes", exitCode, len(stdout))
	} else {
		res.CapturedValue = stdout
	}
	return res
}

// killedByCeiling reports whether a completed exec was cut short by the never-hang ceiling rather
// than returning a status of its own: either the step ctx expired, or the process died by signal
// (exec reports -1 for "no exit status", which is what SIGKILL from CommandContext produces).
// Checked together because the two do not always coincide — an in-container RunCapture can surface
// the signal death without the local ctx having expired yet, and a ctx cancelled by an outer
// deadline can land before the child's status is observed.
func killedByCeiling(ctx context.Context, exitCode int) bool {
	return ctx.Err() != nil || exitCode == -1
}

// envExports renders the step's env: modifier as shell export lines, so the
// executed command sees the step env. Values are shell-quoted (spec.ShellQuote)
// so a value with spaces or metacharacters survives interpolation. Deterministic
// order (sorted keys) keeps the emitted script stable across runs.
func envExports(env map[string]string) string {
	if len(env) == 0 {
		return ""
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "export %s=%s\n", k, shellquote.ShellQuote(env[k]))
	}
	return b.String()
}

// asRunAs runs an in-venue command as the identity the step's run_as declares. The executor's
// capture leg runs as the venue's connecting user and never escalates (callers add sudo), so the
// verb does it: an empty run_as or `${USER}` (the image user, which is the connecting user) runs
// the command as is; `root`/`0` runs it through `sudo -n` unless the session already is uid 0; any
// other user runs it through `sudo -n -u <user>` unless the session already is that user. A venue
// that cannot escalate fails the step loudly instead of running it unprivileged. The sudo leg is
// built with proc.SudoScriptLine: the stop sequence's group signals cannot reach a process of
// another identity, so the script's own group ends from inside when sudo relays the SIGTERM.
func asRunAs(cmd, runAs string) string {
	runAs = strings.TrimSpace(runAs)
	q := shellquote.ShellQuote(cmd)
	switch runAs {
	case "", "${USER}":
		return cmd
	case "root", "0":
		return `if [ "$(id -u)" = 0 ]; then sh -c ` + q + `; else ` + proc.SudoScriptLine([]string{"sudo", "-n"}, "sh", cmd) + `; fi`
	default:
		u := shellquote.ShellQuote(runAs)
		return `if [ "$(id -un)" = ` + u + ` ]; then sh -c ` + q + `; else ` + proc.SudoScriptLine([]string{"sudo", "-n", "-u", runAs}, "sh", cmd) + `; fi`
	}
}

// wrapContainerCommand is the shared kit helper (FU-11 — formerly duplicated in core + plugins).
var wrapContainerCommand = kit.WrapContainerCommand

// captureCmd runs a host *exec.Cmd through run (its bound stop sequence), capturing
// stdout/stderr/exit.
func captureCmd(cmd *exec.Cmd, run func() error) (string, string, int, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := run()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return stdout.String(), stderr.String(), ee.ExitCode(), nil
		}
		return stdout.String(), stderr.String(), -1, err
	}
	return stdout.String(), stderr.String(), 0, nil
}

// trimPreview is the shared kit helper (FU-11 — formerly duplicated in core + plugins).
var trimPreview = kit.TrimPreview
