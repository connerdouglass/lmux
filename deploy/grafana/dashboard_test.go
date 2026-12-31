package grafana

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/connerdouglass/lmux/metrics"
)

type panelLayout struct {
	ID      int `json:"id"`
	GridPos struct {
		X int `json:"x"`
		Y int `json:"y"`
		W int `json:"w"`
		H int `json:"h"`
	} `json:"gridPos"`
	Targets []struct {
		Expr string `json:"expr"`
	} `json:"targets"`
	Panels []panelLayout `json:"panels"`
}

type dashboardDoc struct {
	Panels     []panelLayout `json:"panels"`
	Templating struct {
		List []struct {
			Query json.RawMessage `json:"query"`
		} `json:"list"`
	} `json:"templating"`
}

func TestDashboardReferencesExportedMetrics(t *testing.T) {
	doc := readDashboard(t)

	allowed := metricAllowlist()

	exprs := collectExpressions(doc)
	metricRE := regexp.MustCompile(`lmux_[a-z0-9_]+`)

	for _, expr := range exprs {
		for _, raw := range metricRE.FindAllString(expr, -1) {
			name := normalizeMetricName(raw)
			if _, ok := allowed[name]; !ok {
				t.Fatalf("dashboard expr %q references unknown metric %q", expr, name)
			}
		}
	}
}

func TestDashboardPanelIDsAreUnique(t *testing.T) {
	doc := readDashboard(t)
	seen := map[int]struct{}{}
	for _, panel := range flattenPanelLayouts(doc.Panels) {
		if _, ok := seen[panel.ID]; ok {
			t.Fatalf("duplicate panel id %d", panel.ID)
		}
		seen[panel.ID] = struct{}{}
	}
}

func TestDashboardPanelsDoNotOverlap(t *testing.T) {
	doc := readDashboard(t)
	layouts := flattenPanelLayouts(doc.Panels)

	for i := 0; i < len(layouts); i++ {
		for j := i + 1; j < len(layouts); j++ {
			if panelsOverlap(layouts[i], layouts[j]) {
				t.Fatalf("panels %d and %d overlap at %+v vs %+v",
					layouts[i].ID, layouts[j].ID, layouts[i].GridPos, layouts[j].GridPos)
			}
		}
	}
}

func readDashboard(t *testing.T) dashboardDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("lmux.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc dashboardDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func metricAllowlist() map[string]struct{} {
	allowed := map[string]struct{}{}
	for _, name := range metrics.ExportedMetricNames {
		allowed[name] = struct{}{}
	}
	for _, name := range []string{
		"go_goroutines",
		"process_cpu_seconds_total",
	} {
		allowed[name] = struct{}{}
	}
	return allowed
}

func normalizeMetricName(raw string) string {
	name := raw
	for _, suffix := range []string{"_bucket", "_sum", "_count"} {
		name = strings.TrimSuffix(name, suffix)
	}
	return name
}

func collectExpressions(doc dashboardDoc) []string {
	exprs := []string{}
	for _, panel := range flattenPanelLayouts(doc.Panels) {
		for _, target := range panel.Targets {
			if target.Expr != "" {
				exprs = append(exprs, target.Expr)
			}
		}
	}
	for _, variable := range doc.Templating.List {
		var q struct {
			Query string `json:"query"`
		}
		if err := json.Unmarshal(variable.Query, &q); err == nil && q.Query != "" {
			exprs = append(exprs, q.Query)
		}
	}
	return exprs
}

func flattenPanelLayouts(panels []panelLayout) []panelLayout {
	out := make([]panelLayout, 0, len(panels))
	for _, panel := range panels {
		if len(panel.Panels) > 0 {
			out = append(out, flattenPanelLayouts(panel.Panels)...)
			continue
		}
		out = append(out, panel)
	}
	return out
}

func panelsOverlap(a, b panelLayout) bool {
	if a.GridPos.W == 0 || a.GridPos.H == 0 || b.GridPos.W == 0 || b.GridPos.H == 0 {
		return false
	}

	ax1, ay1 := a.GridPos.X, a.GridPos.Y
	ax2, ay2 := ax1+a.GridPos.W, ay1+a.GridPos.H
	bx1, by1 := b.GridPos.X, b.GridPos.Y
	bx2, by2 := bx1+b.GridPos.W, by1+b.GridPos.H

	return ax1 < bx2 && bx1 < ax2 && ay1 < by2 && by1 < ay2
}
