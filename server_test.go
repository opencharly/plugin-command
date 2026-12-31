package command

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/opencharly/sdk/plugintest"
)

func TestThePluginRunsACommandInTheVenue(t *testing.T) {
	venue := plugintest.NewVenue("")
	plugin := plugintest.Start(t, "./cmd/serve", venue)

	const command = "echo out\necho err >&2; exit 3"
	seen, failed := plugintest.Check(t.Context(), t, plugin, "command", command, map[string]any{"run_as": "postgres"})
	if failed != "" || seen.ExitStatus != 3 || seen.Stdout != "out\n" || seen.Stderr != "err\n" {
		t.Errorf("observed %+v, error %q; want exit status 3, out and err", seen, failed)
	}
	asked := venue.Asked()
	if len(asked) != 1 || asked[0].Run_as != "postgres" || asked[0].Identity != "" || string(asked[0].Command[2]) != command {
		t.Errorf("the venue was asked for %+v, want the text of the check once, as postgres in the check's own venue", asked)
	}

	// A command that reads its input does not swallow the lines after it.
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "command", "cat\necho after", nil); failed != "" || seen.Stdout != "after\n" {
		t.Errorf("observed %+v, error %q; want after", seen, failed)
	}
}

func TestThePluginAnswersAnErrorWhenNothingRan(t *testing.T) {
	venue := plugintest.NewVenue("")
	plugin := plugintest.Start(t, "./cmd/serve", venue)
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "other", "true", nil); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("a call for another verb was served: %+v, error %q", seen, failed)
	}
	// An empty command is not a text the schema takes, so nothing runs in the venue.
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "command", "", nil); !strings.HasPrefix(failed, "invalid: ") || !strings.Contains(failed, "#CommandCheck") || seen.ExitStatus != 0 && seen.Stdout != "" {
		t.Errorf("an empty command: observed %+v, error %q; want invalid naming #CommandCheck", seen, failed)
	}
	if asked := venue.Asked(); len(asked) != 0 {
		t.Errorf("the venue was asked for %+v on an empty command", asked)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	if seen, failed := plugintest.Check(ctx, t, plugin, "command", "sleep 30", nil); !strings.HasPrefix(failed, "deadline: ") {
		t.Errorf("past its deadline: observed %+v, error %q", seen, failed)
	}

	// plugintest.NewVenue answers a refusal as `invalid` with its text, as core does for a venue
	// without the exec access (sdk plugintest.NewVenue, D-COMMAND-1).
	plugin = plugintest.Start(t, "./cmd/serve", plugintest.NewVenue("venue shell does not serve exec"))
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "command", "true", nil); !strings.HasPrefix(failed, "invalid: ") || !strings.Contains(failed, "venue shell does not serve exec") {
		t.Errorf("without exec: observed %+v, error %q", seen, failed)
	}
}
