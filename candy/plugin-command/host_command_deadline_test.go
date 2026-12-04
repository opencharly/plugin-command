package command

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/spec/spec"
)

// processesRunning reports whether any process's command line equals cmdline.
func processesRunning(t *testing.T, cmdline string) bool {
	t.Helper()
	paths, err := filepath.Glob("/proc/[0-9]*/cmdline")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if strings.TrimRight(strings.ReplaceAll(string(raw), "\x00", " "), " ") == cmdline {
			return true
		}
	}
	return false
}

// A host command whose descendant outlives it and holds its output pipe ends at the step's
// deadline: the command's process group is asked to stop and then ended, so the descendant goes
// with it and the step returns. Without the stop sequence the step waits for the descendant
// (here 41s), past every deadline (opencharly/plugin-command#17).
func TestCommandVerb_HostCommandEndsAtItsDeadlineDespiteAnOrphanHoldingThePipe(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	res := verb{}.RunVerb(ctx, &fakeCC{mode: kit.ModeLive},
		&spec.Op{PluginInput: map[string]any{"command": "sleep 41 & echo started; sleep 30", "from_host": true}})
	took := time.Since(start)
	if took > 8*time.Second {
		t.Fatalf("RunVerb returned %s after a 2s deadline; the orphan kept the step open", took)
	}
	if res.Status != kit.StatusFail || !strings.Contains(res.Message, "never-hang ceiling") {
		t.Fatalf("result = %v %q, want the ceiling-kill failure", res.Status, res.Message)
	}
	if processesRunning(t, "sleep 41") {
		t.Fatal("the backgrounded descendant survived the step's deadline")
	}
}
