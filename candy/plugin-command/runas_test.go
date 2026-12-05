package command

import (
	"context"
	"os/exec"
	"os/user"
	"strings"
	"testing"

	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/spec/proc"
	"github.com/opencharly/spec/spec"
)

// TestCommandVerb_RunAsReachesTheVenueScript proves the step's run_as decides the identity the
// in-venue script runs as: root and a named user go through sudo -n as a proc.SudoScriptLine
// (unless the session already is that identity), and an unset run_as or the image user leaves the
// command untouched.
func TestCommandVerb_RunAsReachesTheVenueScript(t *testing.T) {
	rootLine := proc.SudoScriptLine([]string{"sudo", "-n"}, "sh", "echo hi")
	cases := []struct {
		runAs string
		want  []string
		deny  string
	}{
		{runAs: "", want: []string{"echo hi"}, deny: "sudo"},
		{runAs: "${USER}", want: []string{"echo hi"}, deny: "sudo"},
		{runAs: "root", want: []string{`if [ "$(id -u)" = 0 ]; then sh -c 'echo hi'; else ` + rootLine + `; fi`}},
		{runAs: "0", want: []string{rootLine}},
		{runAs: "postgres", want: []string{`if [ "$(id -un)" = 'postgres' ]; then sh -c 'echo hi'; else ` + proc.SudoScriptLine([]string{"sudo", "-n", "-u", "postgres"}, "sh", "echo hi") + `; fi`}},
	}
	for _, tc := range cases {
		t.Run("run_as="+tc.runAs, func(t *testing.T) {
			rec := &recordingExec{}
			cc := &fakeCC{mode: kit.ModeLive, exec: rec}
			res := verb{}.RunVerb(context.Background(), cc, &spec.Op{
				PluginInput: map[string]any{"command": "echo hi"},
				RunAs:       tc.runAs,
			})
			if res.Status != kit.StatusPass {
				t.Fatalf("want pass, got %v: %s", res.Status, res.Message)
			}
			for _, w := range tc.want {
				if !strings.Contains(rec.script, w) {
					t.Errorf("script missing %q:\n%s", w, rec.script)
				}
			}
			if tc.deny != "" && strings.Contains(rec.script, tc.deny) {
				t.Errorf("script must not contain %q:\n%s", tc.deny, rec.script)
			}
		})
	}
}

// TestAsRunAs_Live runs the generated script in a real shell: as the current user it takes the
// direct branch, and as root it reports uid 0 — through sudo -n where the host allows it, which is
// skipped visibly where it does not.
func TestAsRunAs_Live(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("sh", "-c", asRunAs("id -un", me.Username)).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != me.Username {
		t.Fatalf("run_as=%s: got %q (%v), want %q", me.Username, out, err, me.Username)
	}
	if me.Uid != "0" && exec.Command("sudo", "-n", "true").Run() != nil {
		t.Skip("passwordless sudo unavailable on this host — the root branch needs it")
	}
	out, err = exec.Command("sh", "-c", asRunAs("id -u", "root")).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "0" {
		t.Fatalf("run_as=root: got %q (%v), want 0", out, err)
	}
}
