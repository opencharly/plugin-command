// Package command is the importable, host-coupled `command` check verb: run a shell command
// in-container / host-side / backgrounded and return what it observed (exit status, stdout,
// stderr). The runner applies the step's exit_status, stdout, stderr, expect_non_zero and
// skip_exit once, for every verb (D-ROLE-5). The verb's own input is the command and where it
// runs; its comparison-free observation is the whole of its work.
//
// RunVerb needs the live kit.CheckContext (Exec under in-container, host os/exec under
// from_host, AddBackground for the fire-and-forget path), so it is COMPILED-IN.
package command

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/opencharly/plugin-command/candy/plugin-command/params"
	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/spec/proc"
	"github.com/opencharly/spec/shellquote"
	"github.com/opencharly/spec/spec"
)

//go:embed schema/*.cue
var schemaFS embed.FS

// NewCheckVerb returns the command verb as a kit.CheckVerbProvider for compiled-in registration.
func NewCheckVerb() kit.CheckVerbProvider { return verb{} }

// NewMeta advertises verb:command (plugin_input #CommandInput) + the embedded CUE schema, via
// sdk.NewMeta — the ONE describe half a plugin serves (charly's compiled-in registration reads
// it through Describe).
func NewMeta() *sdk.Meta {
	return sdk.NewMeta(
		[]sdk.ProvidedCapability{{Class: "verb", Word: "command", InputDef: "#CommandInput"}},
		schemaFS)
}

type verb struct{}

func (verb) Reserved() string { return "command" }

// RunVerb runs the command via the live CheckContext and returns the observation — the exit
// status and the captured stdout/stderr — for the runner to judge against the step's
// exit_status, stdout, stderr, expect_non_zero and skip_exit fields (D-ROLE-5). in-container
// (default) via cc.Exec; host-side (from_host / in_container:false) via os/exec under ModeLive;
// background (host-side, fire-and-forget) registers the PID with the plan via
// cc.AddBackground. The command and location flags ride step.Input (params.CommandInput).
func (verb) RunVerb(ctx context.Context, cc kit.CheckContext, step *spec.Step) spec.CheckOutput {
	var in params.CommandInput
	if fields, ok := step.Input.(map[string]any); ok {
		kit.DecodeInput(fields, &in)
	}

	inContainer := true
	if in.InContainer != nil {
		inContainer = *in.InContainer
	}
	if in.FromHost {
		inContainer = false
	}

	cmd := in.Command

	// Background path — host-side only, fire-and-forget. Plan teardown reaps via SIGTERM.
	if in.Background {
		if inContainer {
			return kit.Failf("background: true is host-side only (set in_container: false or from_host: true)")
		}
		if cc.Mode() == kit.ModeBox {
			return kit.Failf("background command is not observable under charly check box")
		}
		c := exec.Command("sh", "-c", cmd) // not CommandContext — survives ctx cancel
		if err := c.Start(); err != nil {
			return kit.Failf("background start: %v", err)
		}
		cc.AddBackground(c.Process.Pid)
		// Reap asynchronously so a kill: SIGKILL doesn't leave a zombie.
		go func() { _ = c.Wait() }()
		return kit.Observe(fmt.Sprintf("backgrounded pid=%d", c.Process.Pid))
	}

	var stdout, stderr string
	var exitCode int
	var err error
	started := time.Now()
	if inContainer {
		stdout, stderr, exitCode, err = cc.Exec().RunCapture(ctx, wrapContainerCommand(asRunAs(cmd, step.RunAs)))
	} else {
		if cc.Mode() == kit.ModeBox {
			return kit.Failf("host-side command is not observable under charly check box")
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
	// and/or an expired ctx. It stays a failed comparison that names its own mechanism: a killed
	// probe DID NOT demonstrate the property it asserts, and the observation must not read like
	// "the command returned -1".
	if killedByCeiling(ctx, exitCode) {
		return kit.Failf("probe killed by never-hang ceiling after %s (no exit status — the process was signalled, not returned); command: %s",
			elapsed.Round(time.Millisecond), trimPreview(in.Command))
	}
	return spec.CheckOutput{ExitStatus: exitCode, Stdout: stdout, Stderr: stderr}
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
