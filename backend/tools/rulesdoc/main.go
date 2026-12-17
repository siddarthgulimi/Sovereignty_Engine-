// Command rulesdoc prints the engine's rule catalog as a Markdown table.
// Regenerate docs/RULES.md after adding a rule:
//
//	go run ./tools/rulesdoc > ../docs/RULES.md
package main

import (
	"fmt"
	"strings"

	"github.com/panaceavista/sovereignty-suite/internal/engine"
)

func main() {
	fmt.Println("# Rule catalog\n\nEvery check the embedded Sovereignty Engine evaluates. Generated from `backend/internal/engine/rules.go` by `go run ./tools/rulesdoc`.\n\n\"Sensitive\" means the dataset's data class is listed in the app policy's `sensitive_classes` (default PII, PHI, FINANCIAL, GOV_SECRET).")
	area := ""
	for _, r := range engine.RuleCatalog {
		if r.Area != area {
			area = r.Area
			fmt.Printf("\n## %s rules\n\n| Rule | Category | Title | Fires when | Severity |\n|---|---|---|---|---|\n", strings.Title(area))
		}
		esc := func(s string) string { return strings.ReplaceAll(s, "|", "\\|") }
		fmt.Printf("| `%s` | %s | %s | %s | %s |\n", r.RuleID, r.Category, esc(r.Title), esc(r.Condition), esc(r.Severity))
	}
}
