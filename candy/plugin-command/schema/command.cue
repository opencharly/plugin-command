// The `command` verb: run a shell command where the check runs, and report its exit status, stdout
// and stderr. The check's own fields (id, on, run_as, timeout, exit_status, stdout, stderr) are the
// contract's, not the verb's (D-VERB-3).
//
// params/cue_types_gen.go is generated from this file; schema_test.go holds the two together.

package schema

import "github.com/opencharly/spec/schema"

// #CommandCheck — the check's own keys for this verb.
#CommandCheck: {command!: schema.#Text, schema.#ArtifactPhase...}
