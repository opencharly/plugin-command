// Package command is the `command` check verb: it runs a shell command where the check runs and
// reports its exit status, stdout and stderr. Core compares them with what the check expects (D-ROLE-5).
//
// One server serves it in both places a plugin runs: core calls NewServer in its own process for
// the copy its binary carries, and cmd/serve starts the same server as a process of its own
// (D-CORE-4, D-PROTO-3).
package command

import (
	"context"
	"embed"

	"github.com/opencharly/plugin-command/params"
	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

//go:embed cue.mod schema
var module embed.FS

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer {
	return sdk.NewVerbServer("github.com/opencharly/plugin-command", module, "schema", "command", observe)
}

// observe asks core to run the command in the check's venue as the check's `run_as` (D-VENUE-5).
func observe(ctx context.Context, check *sdk.VerbCheck, in params.CommandCheck) (spec.CheckOutput, error) {
	stdout, stderr, exit, err := check.Run(ctx, string(in))
	return spec.CheckOutput{ExitStatus: exit, Stdout: stdout, Stderr: stderr}, err
}
