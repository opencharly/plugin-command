// The `command` plugin's OWN CUE schema — the typed plugin_input for the `command` verb
// (run a shell command in-container/host and report its exit status, stdout and stderr).
//
//  1. GENERATE the Go param struct — the schema→Go pipeline concatenates this file under a
//     `package params` header and generates the Go struct from it into
//     ../params/cue_types_gen.go; never hand-edit the generated file.
//  2. VALIDATE authored input AT RUNTIME — the host splices this schema onto the base and
//     validates every authored `command:` step's input against #CommandInput.
//
// SELF-CONTAINED: every field is a bare primitive referencing NO base def, so it compiles
// standalone AND splices onto the base.
//
// FIELD SPLIT: ONLY the command-EXCLUSIVE fields live here. The step-level matchers
// (exit_status, stdout, stderr, expect_non_zero, skip_exit) are the step's own fields,
// judged by the runner once for every verb (D-ROLE-5), and the shared step fields (id,
// run_as, timeout) stay with the step — none of them is reproduced here.
#CommandInput: {
	// command — the shell command to run (the verb discriminator; multi-line OK).
	command: string & !="" @go(Command)
	// in_container — run via `podman exec` (default true) or host-side `sh -c` (false).
	// A tri-state pointer so an absent key means "in container".
	in_container?: bool @go(InContainer,type=*bool)
	// background — host-side fire-and-forget; plan teardown reaps via SIGTERM.
	background?: bool @go(Background)
	// from_host — force host-side execution (equivalent to in_container: false).
	from_host?: bool @go(FromHost)
}
