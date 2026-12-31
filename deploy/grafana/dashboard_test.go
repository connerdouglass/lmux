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

func TestDashboardReferencesExportedMetrics(t *testing.T) {
	path := filepath.Join("lmux.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var doc struct {
		Panels []struct {
			Targets []struct {
				Expr string `json:"expr"`
			} `json:"targets"`
		} `json:"panels"`
		Templating struct {
			List []struct {
				Query json.RawMessage `json:"query"`
			} `json:"list"`
		} `json:"templating"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}

	allowed := map[string]struct{}{}
	for _, name := range metrics.ExportedMetricNames {
		allowed[name] = struct{}{}
	}
	// Grafana runtime/process and histogram bucket suffixes used in quantile queries.
	for _, name := range []string{
		"go_goroutines",
		"process_cpu_seconds_total",
	} {
		allowed[name] = struct{}{}
	}

	metricRE := regexp.MustCompile(`([a-zA-Z_:][a-zA-Z0-9_:]*)(?:\{|\[|$)`)

	exprs := []string{}
	for _, panel := range doc.Panels {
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

	for _, expr := range exprs {
		for _, match := range metricRE.FindAllStringSubmatch(expr, -1) {
			name := match[1]
			if strings.HasPrefix(name, "histogram_quantile") ||
				strings.HasPrefix(name, "label_values") ||
				strings.HasPrefix(name, "sum") ||
				strings.HasPrefix(name, "rate") {
				continue
			}
			name = strings.TrimSuffix(name, "_bucket")
			if _, ok := allowed[name]; !ok {
				t.Fatalf("dashboard expr %q references unknown metric %q", expr, name)
			}
		}
	}
}
