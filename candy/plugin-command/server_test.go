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
	if err != nil {
		return spec.CheckOutput{}, status.Code(err).String()
	}
	var seen spec.CheckOutput
	if len(out.GetErrorJson()) == 0 {
		if err := json.Unmarshal(out.GetCheck(), &seen); err != nil {
			t.Fatal(err)
		}
	}
	return seen, string(out.GetErrorJson())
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

	seen, failed := check(t, t.Context(), plugin, "verb:command", "echo out; echo err >&2; exit 3", `,"run_as":"postgres"`)
	if failed != "" || seen.ExitStatus != 3 || seen.Stdout != "out\n" || seen.Stderr != "err\n" {
		t.Errorf("observed %+v, error %s; want exit 3, out and err", seen, failed)
	}
	select {
	case in := <-h.asked:
		if in.Run_as != "postgres" || in.Identity != "" {
			t.Errorf("the verb asked core for user %q in %q, want postgres in the check's own venue", in.Run_as, in.Identity)
		}
	default:
		t.Error("the verb answered without asking core to run the command")
	}

	// A command that reads its input does not swallow the lines after it.
	if seen, failed := check(t, t.Context(), plugin, "verb:command", "cat\necho after", ""); failed != "" || seen.Stdout != "after\n" {
		t.Errorf("observed %+v, error %s; want after", seen, failed)
	}
}

func TestThePluginAnswersAnErrorWhenNothingRan(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", newHost(""))

	if seen, failed := check(t, t.Context(), plugin, "verb:other", "true", ""); !strings.Contains(failed, `"invalid"`) {
		t.Errorf("a call for another verb was served: %+v %s", seen, failed)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	if seen, failed := check(t, ctx, plugin, "verb:command", "sleep 30", ""); !strings.Contains(strings.ToLower(failed), "deadline") {
		t.Errorf("past its deadline: observed %+v, error %s", seen, failed)
	}

	plugin = plugintest.Start(t, "./cmd/serve", newHost("venue shell does not serve exec"))
	if seen, failed := check(t, t.Context(), plugin, "verb:command", "true", ""); !strings.Contains(failed, `"denied"`) {
		t.Errorf("without exec: observed %+v, error %s", seen, failed)
	}
}
