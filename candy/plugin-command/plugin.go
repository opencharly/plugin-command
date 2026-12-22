// Package command is the `command` check verb: it runs a shell command where the check runs and
// reports its exit status, stdout and stderr. The runner compares them with what the check expects
// (D-ROLE-5).
//
// One server serves it in both places a plugin runs: core calls NewServer in its own process for
// the copy its binary carries, and cmd/serve starts the same server as a process of its own
// (D-CORE-4, D-PROTO-3).
package command

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/opencharly/plugin-command/candy/plugin-command/params"
	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/kit"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// module is the Go module that serves the plugin.
const module = "github.com/opencharly/plugin-command/candy/plugin-command"

// NewMeta is the plugin's `describe` answer: its module and the method of its one key (D-PROTO-5).
func NewMeta() *sdk.Meta {
	d := spec.DescribeOutput{Module: module}
	d.Method.Verb = map[string][]spec.Word{"command": {"check"}}
	return sdk.NewMeta(d)
}

// server answers `describe` through sdk.Meta and `check` through sdk.CheckRow, which decodes the
// validated input and runs the verb. Every other method of the table is refused.
type server struct {
	*sdk.Meta
	*sdk.CheckRow
}

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer { return server{NewMeta(), sdk.NewCheckRow(verb{})} }

// CLIMain refuses: a verb is called in a check and has no command line.
func CLIMain(args []string) int {
	fmt.Fprintf(os.Stderr, "plugin-command: a verb has no command line (asked with %q)\n", args)
	return 2
}

type verb struct{}

func (verb) Reserved() string { return "command" }

// RunVerb asks core to run the command in the check's venue as the check's `run_as` (D-VENUE-5).
func (verb) RunVerb(ctx context.Context, cc spec.CheckContext, step *spec.Step) spec.CheckOutput {
	var in params.CommandCheck
	raw, err := json.Marshal(step.Input)
	if err == nil {
		err = json.Unmarshal(raw, &in)
	}
	if err != nil {
		return kit.Failf("command input: %v", err)
	}
	// An access core refuses and a deadline that passes are the check row's to answer, as errors.
	stdout, stderr, exit, err := cc.Exec().RunCapture(ctx, spec.WrapContainerCommand(string(in.Command)))
	if err != nil {
		return kit.Failf("%v", err)
	}
	return spec.CheckOutput{ExitStatus: exit, Stdout: stdout, Stderr: stderr}
}
