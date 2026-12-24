package claudecode

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tokenlore/tokenlore/toolalias"
)

// MCP-Namen kommen nur verschleiert in der Anfragezeile an.
func TestScanAliasesMCPToolNames(t *testing.T) {
	a, err := toolalias.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := ToolAlias
	ToolAlias = a.Alias
	t.Cleanup(func() { ToolAlias = old })
	c, root := newScanEnv(t)
	l := strings.Replace(lineC, `"content":[{"type":"text","text":"x"}]`,
		`"content":[{"type":"tool_use","name":"Read"},{"type":"tool_use","name":"mcp__kanboard__get_task"}]`, 1)
	write(t, filepath.Join(root, "projects", "P", "s1.jsonl"), l+"\n")
	b, _, warns := scan(t, c, emptyState(t))
	if len(b) != 1 || len(warns) != 0 {
		t.Fatalf("Anfragen %v, Warnungen %v", ids(b), warns)
	}
	want := a.Alias("mcp__kanboard__get_task")
	if b[0].Tools["Read"] != 1 || b[0].Tools[want] != 1 || len(b[0].Tools) != 2 {
		t.Fatalf("Tools %v", b[0].Tools)
	}
	for name := range b[0].Tools {
		if strings.Contains(name, "kanboard") {
			t.Fatalf("Klarname geliefert: %v", b[0].Tools)
		}
	}
}
