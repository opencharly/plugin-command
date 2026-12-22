package command

import (
	"bytes"
	"flag"
	"os"
	"regexp"
	"slices"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schemacompose"
	"github.com/opencharly/spec/schemaparams"
)

func TestTheSchemaTakesACommandAndNothingElse(t *testing.T) {
	ctx := cuecontext.New()
	module, err := schemacompose.ServedSchema(ctx, os.DirFS("."), "schema")
	if err != nil {
		t.Fatal(err)
	}
	def := module.LookupPath(cue.ParsePath("#CommandCheck"))
	fields, err := def.Fields(cue.Optional(true))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for fields.Next() {
		names = append(names, fields.Selector().Unquoted())
	}
	slices.Sort(names)
	if want := []string{"command", "phase"}; !slices.Equal(names, want) {
		t.Errorf("the input has the fields %q, want %q: the check's own fields are spec's (D-VERB-3)", names, want)
	}
	for input, valid := range map[string]bool{
		`{"command":"true"}`:                           true,
		`{"command":"true","phase":"ready"}`:           true,
		`{}`:                                           false,
		`{"command":""}`:                               false,
		`{"command":["true"]}`:                         false,
		`{"command":{"command":"true"}}`:               false,
		`{"command":"true","phase":"later"}`:           false,
		`{"command":"true","in_container":false}`:      false,
		`{"command":"true","from_host":true}`:          false,
		`{"command":"true","background":true}`:         false,
		`{"command":"true","exit_status":1}`:           false,
		`{"command":"true","stdout":{"contains":"x"}}`: false,
	} {
		err := def.Unify(ctx.CompileString(input)).Validate(cue.Concrete(true))
		if (err == nil) != valid {
			t.Errorf("%s: %v, want valid=%v", input, err, valid)
		}
	}
}

var update = flag.Bool("update", false, "write params/cue_types_gen.go from the schema")

func TestTheGoTypeIsGeneratedFromTheSchema(t *testing.T) {
	const file = "params/cue_types_gen.go"
	generated, err := schemaparams.Generate("schema", "params")
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(file, generated, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	committed, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(generated, committed) {
		t.Errorf("%s is not what the schema generates; run: go test -run %s . -update", file, t.Name())
	}
}

// The module file has to name a version of spec, and nothing reads it (D-SCH-8), so it could only
// mislead if it differed from the one go.mod links.
func TestTheSchemaModuleNamesTheLinkedSpec(t *testing.T) {
	gomod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	cuemod, err := os.ReadFile("cue.mod/module.cue")
	if err != nil {
		t.Fatal(err)
	}
	linked := regexp.MustCompile(`github\.com/opencharly/spec (v\S+)`).FindSubmatch(gomod)
	named := regexp.MustCompile(`"github\.com/opencharly/spec@v0": v: "(v[^"]+)"`).FindSubmatch(cuemod)
	if linked == nil || named == nil || !bytes.Equal(linked[1], named[1]) {
		t.Errorf("go.mod links spec %q and cue.mod/module.cue names %q", linked, named)
	}
}
