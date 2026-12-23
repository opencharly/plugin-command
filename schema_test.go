package command

import (
	"testing"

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
