package server_http

import (
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestPriorityClassCoverageRejectsUnknownRoutes(t *testing.T) {
	t.Parallel()
	if err := validatePriorityClassCoverage([]echo.RouteInfo{{Method: "GET", Path: "/health"}}); err != nil {
		t.Fatal(err)
	}
	err := validatePriorityClassCoverage([]echo.RouteInfo{{Method: "POST", Path: "/future/unclassified"}})
	if err == nil || !strings.Contains(err.Error(), "POST /future/unclassified") {
		t.Fatalf("coverage = %v, want unclassified method and path", err)
	}
	if err := ValidatePriorityClassCoverage(); err != nil {
		t.Fatal(err)
	}
}

func TestPriorityClassRulesKeepExactAndSegmentBoundaries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		path string
		want string
	}{
		{path: "/health", want: "infrastructure"},
		{path: "/health/extra", want: "unclassified"},
		{path: "/tokenized", want: "unclassified"},
		{path: "/token/extra", want: "interactive_auth"},
		{path: "/api/admin/v1/audit-events", want: "management_bulk"},
		{path: "/api/admin/v1/audit-events/:id", want: "management"},
		{path: "/realms/:tenant/api/admin/v1/groups/:group/members/exports/:job", want: "management_bulk"},
	} {
		if got := string(ClassifyRoute(tc.path)); got != tc.want {
			t.Errorf("ClassifyRoute(%q) = %s, want %s", tc.path, got, tc.want)
		}
	}
	reference := RenderPriorityClassReference()
	if !strings.Contains(reference, "## 分類規則") || !strings.Contains(reference, "| 1 | `/health` | 完全一致 | `infrastructure` |") {
		t.Fatal("reference does not include the ordered classification rules")
	}
}
