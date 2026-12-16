package command

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// The plugin's OWN schema, validated against the input the verb actually decodes.
//
// The runtime gate for a plugin_input lives in charly core
// (validateAuthoredPluginInput: unify the authored JSON with the served def, then
// Validate(cue.Concrete(true))), and it runs at DISPATCH — a step's plugin_input is
// only checked when the verb is invoked, never by `charly box validate` on the
// manifest. That leaves a hole on THIS side of the boundary: the schema a plugin
// ships and the plugin_input shape the plugin decodes can drift apart, and the
// drift is only discovered when a step runs.
//
// #CommandInput is SELF-CONTAINED (every field is a bare primitive referencing no
// base def — the schema header states this), so it compiles standalone and can be
// validated here against the plugin's own embedded source, with no base and no
// charly binary. The def is a CUE DEFINITION, so it is closed: an unknown field is
// rejected — which is what makes the "accepts skip_exit" case a real assertion
// rather than a tautology.

// commandInputDef compiles the plugin's embedded schema and returns its
// #CommandInput definition, the exact def the runtime gate unifies authored
// plugin_input against.
func commandInputDef(t *testing.T) cue.Value {
	t.Helper()
	src, err := schemaFS.ReadFile("schema/command.cue")
	if err != nil {
		t.Fatalf("read embedded schema: %v", err)
	}
	ctx := cuecontext.New()
	v := ctx.CompileBytes(src, cue.Filename("schema/command.cue"))
	if v.Err() != nil {
		t.Fatalf("compile schema: %v", v.Err())
	}
	def := v.LookupPath(cue.ParsePath("#CommandInput"))
	if def.Err() != nil {
		t.Fatalf("lookup #CommandInput: %v", def.Err())
	}
	return def
}

// validateCommandInput mirrors charly core's validateAuthoredPluginInput: unify
// the authored JSON with the def, then validate requiring concreteness.
func validateCommandInput(t *testing.T, def cue.Value, inputJSON string) error {
	t.Helper()
	ctx := cuecontext.New()
	in := ctx.CompileString(inputJSON)
	if in.Err() != nil {
		t.Fatalf("compile input: %v", in.Err())
	}
	return def.Unify(in).Validate(cue.Concrete(true))
}

// TestCommandInputSchema_AcceptsTheVerbInput proves the shipped schema carries the
// command-exclusive fields the verb reads.
func TestCommandInputSchema_AcceptsTheVerbInput(t *testing.T) {
	def := commandInputDef(t)
	for _, input := range []string{
		`{"command":"true"}`,
		`{"command":"echo x","in_container":false}`,
		`{"command":"scripts/check-foo.mjs","from_host":true}`,
		`{"command":"sleep 0.2","from_host":true,"background":true}`,
	} {
		if err := validateCommandInput(t, def, input); err != nil {
			t.Errorf("schema rejected valid input %s: %v", input, err)
		}
	}
}

// TestCommandInputSchema_RejectsStepLevelFields proves the step-level fields the runner
// judges (exit_status, stdout, stderr, expect_non_zero, skip_exit) are not accepted in the
// verb's input: they are the step's own fields (D-ROLE-5), so a copy under the verb key
// would be silently ignored. The def is closed, and this is the negative control for that.
func TestCommandInputSchema_RejectsStepLevelFields(t *testing.T) {
	def := commandInputDef(t)
	for _, input := range []string{
		`{"command":"true","skip_exit":3}`,
		`{"command":"true","expect_non_zero":true}`,
		`{"command":"true","exit_status":1}`,
		`{"command":"true","stdout":{"contains":"x"}}`,
	} {
		if err := validateCommandInput(t, def, input); err == nil {
			t.Errorf("schema accepted the step-level field in verb input %s", input)
		}
	}
}

// TestCommandInputSchema_RejectsUnknownField is the NEGATIVE CONTROL for the acceptance
// test: the def is closed, so a typo'd field is refused.
func TestCommandInputSchema_RejectsUnknownField(t *testing.T) {
	def := commandInputDef(t)
	if err := validateCommandInput(t, def, `{"command":"true","from_hots":true}`); err == nil {
		t.Error("schema accepted an unknown field (from_hots) — the def is not closed")
	}
}

// TestCommandInputSchema_RejectsWrongType proves in_container is typed as a boolean, not a
// string that would decode into nothing.
func TestCommandInputSchema_RejectsWrongType(t *testing.T) {
	def := commandInputDef(t)
	if err := validateCommandInput(t, def, `{"command":"true","in_container":"false"}`); err == nil {
		t.Error("schema accepted in_container as a string")
	}
}

// TestCommandInputSchema_RequiresCommand proves the verb's required field holds.
func TestCommandInputSchema_RequiresCommand(t *testing.T) {
	def := commandInputDef(t)
	if err := validateCommandInput(t, def, `{"from_host":true}`); err == nil {
		t.Error("schema accepted an input with no command")
	}
}
