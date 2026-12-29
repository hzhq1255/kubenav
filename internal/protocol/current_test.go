package protocol_test

import (
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

func TestCurrentMachineIndependentReferences(t *testing.T) {
	entry := &model.Entry{ID: "id-a", Name: "dev"}
	global := &model.Entry{ID: "id-b", Name: "prod"}
	for _, cur := range []activation.Current{
		{Managed: entry}, {Global: global}, {Managed: entry, Global: global},
	} {
		got := protocol.ProjectCurrent(cur)
		if (got.Entry == nil) != (cur.Managed == nil) || got.Entry != nil && *got.Entry != (protocol.EntryRef{ID: "id-a", Name: "dev"}) {
			t.Errorf("entry=%+v managed=%+v", got.Entry, cur.Managed)
		}
		if (got.GlobalDefault == nil) != (cur.Global == nil) || got.GlobalDefault != nil && *got.GlobalDefault != (protocol.EntryRef{ID: "id-b", Name: "prod"}) {
			t.Errorf("globalDefault=%+v global=%+v", got.GlobalDefault, cur.Global)
		}
	}
}
