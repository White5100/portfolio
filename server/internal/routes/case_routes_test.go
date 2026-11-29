package routes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The case bundle is committed as fixtures. Loading it through the same
// builder as POST /api/routes catches swapped coordinates, bad stop references
// and geometry regressions before the demo.
func TestCommittedCaseRoutesAreValid(t *testing.T) {
	patterns := []string{
		"../../../demo/case-routes/*.json",
		"../../../demo/case-routes/rnis/*.json",
	}
	total := 0
	for _, pattern := range patterns {
		files, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatalf("glob %s: %v", pattern, err)
		}
		if len(files) == 0 {
			t.Fatalf("no case routes in %s", pattern)
		}
		for _, file := range files {
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("read %s: %v", file, err)
			}
			var request routeImportRequest
			if err := json.Unmarshal(content, &request); err != nil {
				t.Fatalf("parse %s: %v", file, err)
			}
			route, err := buildRoute(request)
			if err != nil {
				t.Fatalf("%s: %v", file, err)
			}
			if len(route.Geometry) < 2 || len(route.Stops) == 0 {
				t.Fatalf("%s: empty geometry or stops", file)
			}
			if route.Direction != "forward" && route.Direction != "reverse" {
				t.Fatalf("%s: unexpected direction %q", file, route.Direction)
			}
			total++
		}
	}
	if total < 7 {
		t.Fatalf("expected at least 7 case routes, got %d", total)
	}
}
