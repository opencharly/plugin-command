package command

import (
	"testing"

	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/plugintest"
)

func TestTheSchemaTakesACommandAndNothingElse(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{"#CommandCheck": {
		`"true"`:                             true,
		`"echo a\necho b"`:                   true,
		`""`:                                 false,
		`["true"]`:                           false,
		`{}`:                                 false,
		`{"command":"true"}`:                 false,
		`{"command":"true","phase":"ready"}`: false,
	}})
}

// The verb asks core for `exec` alone, and its schema says so (D-VENUE-2, D-SCH-10).
func TestTheVerbNeedsExecAlone(t *testing.T) {
	v, err := sdk.NewSchemaValidator(module, "schema")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate("#CommandAccess", []string{"exec"}); err != nil {
		t.Fatalf("#CommandAccess does not say exec: %v", err)
	}
	for _, wrong := range [][]string{{}, {"exec", "display"}, {"copy"}} {
		if v.Validate("#CommandAccess", wrong) == nil {
			t.Errorf("#CommandAccess takes %v", wrong)
		}
	}
}
