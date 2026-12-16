package command

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/spec/spec"
)

// fakeExec is a kit.Executor returning a canned stdout + exit — the in-container command
// RunCapture leg.
type fakeExec struct {
	stdout string
	exit   int
}

func (f *fakeExec) RunCapture(context.Context, string) (string, string, int, error) {
	return f.stdout, "", f.exit, nil
}
func (f *fakeExec) Kind() string { return "container" }

// fakeCC is a minimal kit.CheckContext exercising the command verb's Exec + Mode legs.
type fakeCC struct {
	mode kit.RunMode
	exec kit.Executor
}

func (c *fakeCC) Exec() kit.Executor { return c.exec }
func (c *fakeCC) Mode() kit.RunMode  { return c.mode }
func (c *fakeCC) HTTPDo(context.Context, kit.HTTPRequest) (kit.HTTPResponse, error) {
	return kit.HTTPResponse{}, nil
}
func (c *fakeCC) ResolveEndpoint(context.Context, int) (string, error) { return "", nil }
func (c *fakeCC) ResolveGraphicsEndpoint(context.Context, string) (kit.GraphicsEndpoint, error) {
	return kit.GraphicsEndpoint{}, nil
}
func (c *fakeCC) ResolveImageLabel(context.Context, string) (string, error) { return "", nil }
func (c *fakeCC) DialTimeout() time.Duration                                { return 3 * time.Second }
func (c *fakeCC) Box() string                                               { return "" }
func (c *fakeCC) Instance() string                                          { return "" }
func (c *fakeCC) Distros() []string                                         { return nil }
func (c *fakeCC) AddBackground(int)                                         {}
func (c *fakeCC) InvokeProvider(context.Context, string, string, string, []byte, []byte) ([]byte, error) {
	return nil, nil
}

// commandStep is a `command:` step whose authored input is the command verb's value.
func commandStep(input map[string]any) *spec.Step {
	return &spec.Step{Verb: "command", Input: input}
}

// runCommandVerb drives the in-container leg over a canned exit.
func runCommandVerb(exit int, input map[string]any) spec.CheckOutput {
	cc := &fakeCC{mode: kit.ModeLive, exec: &fakeExec{exit: exit}}
	return verb{}.RunVerb(context.Background(), cc, commandStep(input))
}

// TestCommandVerb_ObservesExitAndStdout proves the verb returns what it observed — the exit
// status and the captured stdout — and no verdict: the runner judges the step's fields
// (D-ROLE-5).
func TestCommandVerb_ObservesExitAndStdout(t *testing.T) {
	cc := &fakeCC{mode: kit.ModeLive, exec: &fakeExec{stdout: "hello from stdout\n", exit: 0}}
	out := verb{}.RunVerb(context.Background(), cc, commandStep(map[string]any{"command": "echo hello"}))
	if out.ExitStatus != 0 || out.Stdout != "hello from stdout\n" || out.Stderr != "" {
		t.Fatalf("observation = exit %d stdout %q stderr %q, want exit 0 and the captured stdout", out.ExitStatus, out.Stdout, out.Stderr)
	}
	if out2 := runCommandVerb(7, map[string]any{"command": "x"}); out2.ExitStatus != 7 {
		t.Fatalf("observation exit = %d, want the command's own code 7 (not a verdict)", out2.ExitStatus)
	}
}

// TestCommandVerb_StepMatchersAreTheRunners proves the step-level fields the runner reads
// (exit_status, expect_non_zero, skip_exit, stdout matcher) act on the verb's observation
// through kit.Judge: the verb itself never applies them.
func TestCommandVerb_StepMatchersAreTheRunners(t *testing.T) {
	zero, three := 0, 3
	out := runCommandVerb(7, map[string]any{"command": "false"})
	if r := kit.Judge(&spec.Step{ExpectNonZero: true}, out); r.Status != kit.StatusPass {
		t.Errorf("expect_non_zero over exit 7: want pass, got %v: %s", r.Status, r.Message)
	}
	step3 := commandStep(map[string]any{"command": "exit 3"})
	step3.ExitStatus = &three
	if r := kit.Judge(step3, runCommandVerb(3, map[string]any{"command": "exit 3"})); r.Status != kit.StatusPass {
		t.Errorf("exit_status 3 over exit 3: want pass, got %v: %s", r.Status, r.Message)
	}
	skip := commandStep(map[string]any{"command": "exit 3"})
	skip.SkipExit = &three
	if r := kit.Judge(skip, runCommandVerb(3, map[string]any{"command": "exit 3"})); r.Status != kit.StatusSkip {
		t.Errorf("skip_exit 3 over exit 3: want skip, got %v: %s", r.Status, r.Message)
	}
	step0 := commandStep(map[string]any{"command": "x"})
	step0.ExitStatus = &zero
	step0.Stdout = &spec.Matcher{Op: "contains", Text: "ok"}
	cc := &fakeCC{mode: kit.ModeLive, exec: &fakeExec{stdout: "not ready\n", exit: 0}}
	if r := kit.Judge(step0, verb{}.RunVerb(context.Background(), cc, step0)); r.Status != kit.StatusFail {
		t.Errorf("stdout matcher against %q: want fail, got %v", "not ready", r.Status)
	}
}

// TestCommandVerb_CeilingKillIsReportedAsSuch: a probe the never-hang ceiling killed returns a
// failed comparison that names its own mechanism, never a bare exit=-1.
func TestCommandVerb_CeilingKillIsReportedAsSuch(t *testing.T) {
	res := runCommandVerb(-1, map[string]any{"command": "sleep 600"})
	if res.ExitStatus == 0 || !strings.Contains(res.Stderr, "never-hang ceiling") {
		t.Fatalf("observation = exit %d stderr %q, want a failed comparison naming the ceiling", res.ExitStatus, res.Stderr)
	}
}

// TestCommandVerb_ExpiredContextIsReportedAsCeilingKill: an expired step context is the ceiling
// firing, the same report.
func TestCommandVerb_ExpiredContextIsReportedAsCeilingKill(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cc := &fakeCC{mode: kit.ModeLive, exec: &fakeExec{exit: 0}}
	res := verb{}.RunVerb(ctx, cc, commandStep(map[string]any{"command": "true"}))
	if res.ExitStatus == 0 || !strings.Contains(res.Stderr, "never-hang ceiling") {
		t.Fatalf("observation = exit %d stderr %q, want the ceiling-kill failure", res.ExitStatus, res.Stderr)
	}
}

// TestCommandVerb_HostSideForeground drives the host-side leg (from_host: true) in a real shell.
func TestCommandVerb_HostSideForeground(t *testing.T) {
	out := verb{}.RunVerb(context.Background(), &fakeCC{mode: kit.ModeLive},
		commandStep(map[string]any{"command": "echo charly-cmd-ok", "from_host": true}))
	if out.ExitStatus != 0 || !strings.Contains(out.Stdout, "charly-cmd-ok") {
		t.Fatalf("host-foreground: exit %d stdout %q stderr %q", out.ExitStatus, out.Stdout, out.Stderr)
	}
}

// TestCommandVerb_Background: the host-side background path starts the command fire-and-forget,
// registers the PID via AddBackground, and reports the backgrounded pid as its observation.
func TestCommandVerb_Background(t *testing.T) {
	out := verb{}.RunVerb(context.Background(), &fakeCC{mode: kit.ModeLive},
		commandStep(map[string]any{"command": "sleep 0.2", "from_host": true, "background": true}))
	if out.ExitStatus != 0 || !strings.Contains(out.Stdout, "backgrounded") {
		t.Fatalf("background: observation = exit %d stdout %q, want exit 0 and a backgrounded pid", out.ExitStatus, out.Stdout)
	}
}

// TestCommandVerb_BackgroundRequiresHostSide: background in-container is an authoring error the
// verb refuses before starting anything.
func TestCommandVerb_BackgroundRequiresHostSide(t *testing.T) {
	out := verb{}.RunVerb(context.Background(), &fakeCC{mode: kit.ModeLive},
		commandStep(map[string]any{"command": "sleep 0.2", "background": true}))
	if out.ExitStatus == 0 || !strings.Contains(out.Stderr, "host-side only") {
		t.Fatalf("background in-container: observation = exit %d stderr %q, want a refusal naming the host-side rule", out.ExitStatus, out.Stderr)
	}
}

// TestCommandVerb_BoxModeRefusesUnobservableLegs: under check box a host-side command (and a
// background one) cannot be observed; the verb returns a failed comparison naming the mode
// rather than a fake pass.
func TestCommandVerb_BoxModeRefusesUnobservableLegs(t *testing.T) {
	for _, input := range []map[string]any{
		{"command": "true", "from_host": true},
		{"command": "true", "from_host": true, "background": true},
	} {
		out := verb{}.RunVerb(context.Background(), &fakeCC{mode: kit.ModeBox},
			commandStep(input))
		if out.ExitStatus == 0 || !strings.Contains(out.Stderr, "charly check box") {
			t.Errorf("input %v under box: observation = exit %d stderr %q, want a refusal naming the mode", input, out.ExitStatus, out.Stderr)
		}
	}
}

// recordingExec is a kit.Executor that records the script it was asked to run.
type recordingExec struct {
	script string
}

func (r *recordingExec) RunCapture(_ context.Context, script string) (string, string, int, error) {
	r.script = script
	return "", "", 0, nil
}
func (r *recordingExec) Kind() string { return "container" }
