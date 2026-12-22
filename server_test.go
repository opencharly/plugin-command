package command

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/opencharly/sdk/plugintest"
	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/exec"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// host is core as the verb sees it: it runs a command in this machine's shell with spec's executor
// and passes on each request.
type host struct {
	pb.UnimplementedCharlyServer
	refuse string
	asked  chan spec.ExecInput
}

func newHost(refuse string) *host { return &host{refuse: refuse, asked: make(chan spec.ExecInput, 8)} }

func (h *host) Exec(stream pb.Charly_ExecServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	var in spec.ExecInput
	if err := json.Unmarshal(first.GetInputJson(), &in); err != nil {
		return err
	}
	h.asked <- in
	if len(in.Command) != 3 || in.Command[0] != "sh" || in.Command[1] != "-c" {
		return status.Errorf(codes.InvalidArgument, "the command is %q, want sh -c and the text of the check", in.Command)
	}
	if h.refuse != "" {
		return status.Error(codes.PermissionDenied, h.refuse)
	}
	stdout, stderr, exit, err := exec.ShellExecutor{}.RunCapture(stream.Context(), string(in.Command[2]))
	if err != nil {
		return err
	}
	for name, text := range map[string]string{"stdout": stdout, "stderr": stderr} {
		chunk := fmt.Appendf(nil, `{"chunk":{"stream":%q,"data":%q}}`, name, base64.StdEncoding.EncodeToString([]byte(text)))
		if err := stream.Send(&pb.TerminalFrame{StreamJson: chunk}); err != nil {
			return err
		}
	}
	return stream.Send(&pb.TerminalFrame{StreamJson: fmt.Appendf(nil, `{"exit":{"exit_status":%d}}`, exit)})
}

// check asks a plugin process for one check of command, as core does.
func check(t *testing.T, ctx context.Context, plugin pb.CharlyClient, key, command, more string) (spec.CheckOutput, string) {
	t.Helper()
	config, err := json.Marshal(map[string]string{"command": command})
	if err != nil {
		t.Fatal(err)
	}
	out, err := plugin.Check(ctx, &pb.CheckInput{
		Check:      fmt.Appendf(nil, `{"config":%s,"venue":{"shell":{},"access":["exec","forward"]},"phase":"deployment"%s}`, config, more),
		HeaderJson: fmt.Appendf(nil, `{"call_id":%q,"key":%q,"project":"sha256:%s","deadline":"60s"}`, strings.Repeat("0", 32), key, strings.Repeat("a", 64)),
	})
	var seen spec.CheckOutput
	if failed := callerror.Received(err, out.GetErrorJson()); failed != nil {
		return seen, failed.Error()
	}
	if err := json.Unmarshal(out.GetCheck(), &seen); err != nil {
		t.Fatal(err)
	}
	return seen, ""
}

func TestThePluginRunsACommandInTheVenue(t *testing.T) {
	h := newHost("")
	plugin := plugintest.Start(t, "./cmd/serve", h)

	d, err := plugin.Describe(t.Context(), &pb.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(d.GetDescribe()), `{"module":"`+module+`","method":{"verb":{"command":["check"]}}}`; got != want {
		t.Errorf("describe answered %s, want %s", got, want)
	}

	const command = "echo out\necho err >&2; exit 3"
	seen, failed := check(t, t.Context(), plugin, "verb:command", command, `,"run_as":"postgres"`)
	if failed != "" || seen.ExitStatus != 3 || seen.Stdout != "out\n" || seen.Stderr != "err\n" {
		t.Errorf("observed %+v, error %s; want exit 3, out and err", seen, failed)
	}
	select {
	case in := <-h.asked:
		if in.Run_as != "postgres" || in.Identity != "" {
			t.Errorf("the verb asked core for user %q in %q, want postgres in the check's own venue", in.Run_as, in.Identity)
		}
		if got := string(in.Command[2]); got != command {
			t.Errorf("the verb asked core for %q, want the text of the check, %q", got, command)
		}
	default:
		t.Error("the verb answered without asking core to run the command")
	}
}

func TestThePluginAnswersAnErrorWhenNothingRan(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", newHost(""))

	if seen, failed := check(t, t.Context(), plugin, "verb:other", "true", ""); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("a call for another verb was served: %+v %s", seen, failed)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	if seen, failed := check(t, ctx, plugin, "verb:command", "sleep 30", ""); !strings.HasPrefix(failed, "deadline: ") {
		t.Errorf("past its deadline: observed %+v, error %s", seen, failed)
	}

	plugin = plugintest.Start(t, "./cmd/serve", newHost("venue shell does not serve exec"))
	if seen, failed := check(t, t.Context(), plugin, "verb:command", "true", ""); !strings.HasPrefix(failed, "denied: ") {
		t.Errorf("without exec: observed %+v, error %s", seen, failed)
	}
}
