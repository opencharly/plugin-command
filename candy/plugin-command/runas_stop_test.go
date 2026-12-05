package command

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	specexec "github.com/opencharly/spec/exec"
)

// commandRunning reports whether a process whose command line equals cmdline is running.
func commandRunning(t *testing.T, cmdline string) bool {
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

// Live, through the venue's own executor and real sudo: a run_as: root step that outlives its
// deadline leaves no root descendant behind once the stop sequence returns. It runs only where
// `sudo -n` works without a password for a non-root user, and skips visibly otherwise.
func TestAsRunAsRootLeavesNoRootDescendantAtTheDeadline(t *testing.T) {
	if me, err := user.Current(); err != nil || me.Uid == "0" {
		t.Skipf("the session is root (%v): run_as: root takes the direct branch, not sudo", err)
	}
	if err := exec.Command("sudo", "-n", "true").Run(); err != nil {
		t.Skipf("sudo -n is unavailable on this host (%v): the live sudo leg is not exercised", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start := time.Now()
	_, _, _, _ = specexec.ShellExecutor{}.RunCapture(ctx, asRunAs("sleep 53 & echo started; sleep 300", "root"))
	if took := time.Since(start); took > 15*time.Second {
		t.Fatalf("the run_as: root step returned after %s", took)
	}
	if commandRunning(t, "sleep 53") {
		t.Fatal("a root descendant of the run_as: root step outlived the deadline")
	}
}

// The same for a named user other than the session's: a process it owns is out of reach of the
// caller's group signals too, so the step's group ends from inside, through the relay.
func TestAsRunAsUserLeavesNoDescendantAtTheDeadline(t *testing.T) {
	if me, err := user.Current(); err != nil || me.Username == "nobody" {
		t.Skipf("the session is nobody (%v): run_as: nobody takes the direct branch", err)
	}
	if err := exec.Command("sudo", "-n", "-u", "nobody", "true").Run(); err != nil {
		t.Skipf("sudo -n -u nobody is unavailable on this host (%v): the live sudo leg is not exercised", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start := time.Now()
	_, _, _, _ = specexec.ShellExecutor{}.RunCapture(ctx, asRunAs("sleep 54 & echo started; sleep 300", "nobody"))
	if took := time.Since(start); took > 15*time.Second {
		t.Fatalf("the run_as: nobody step returned after %s", took)
	}
	if commandRunning(t, "sleep 54") {
		t.Fatal("a descendant of the run_as: nobody step outlived the deadline")
	}
}
