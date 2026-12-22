package command

import (
	"os"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schemacompose"
)

func TestTheSchemaTakesACommandAndNothingElse(t *testing.T) {
	ctx := cuecontext.New()
	module, err := schemacompose.ServedSchema(ctx, os.DirFS("."), "schema")
	if err != nil {
		t.Fatal(err)
	}
	def := module.LookupPath(cue.ParsePath("#CommandCheck"))
	if err := def.Err(); err != nil {
		t.Fatal(err)
	}
	for input, valid := range map[string]bool{
		`"true"`:                             true,
		`"echo a\necho b"`:                   true,
		`""`:                                 false,
		`["true"]`:                           false,
		`{}`:                                 false,
		`{"command":"true"}`:                 false,
		`{"command":"true","phase":"ready"}`: false,
	} {
		err := def.Unify(ctx.CompileString(input)).Validate(cue.Concrete(true))
		if (err == nil) != valid {
			t.Errorf("%s: %v, want valid=%v", input, err, valid)
		}
	}
}
