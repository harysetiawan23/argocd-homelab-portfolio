package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

// Render tests for the catalog RGDs in ../catalog.
//
// Each catalog/<name>/rgd.yaml is rendered against every instance in
// catalog/<name>/testdata/cases/*.yaml and compared with
// catalog/<name>/testdata/golden/<case>.yaml. Regenerate goldens with
//
//	UPDATE_GOLDEN=1 go test ./...
//
// and review the diff: it is the change in what kro would create.

const catalogDir = "../catalog"

func rgdFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(catalogDir, "*", "rgd.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Skipf("no RGDs in %s/*/rgd.yaml", catalogDir)
	}
	return files
}

func baseName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), ".yaml")
}

// templateName is the catalog folder of an RGD file: catalog/<name>/rgd.yaml.
func templateName(rgdPath string) string {
	return filepath.Base(filepath.Dir(rgdPath))
}

func TestTemplateName(t *testing.T) {
	if got := templateName("../catalog/batch-job/rgd.yaml"); got != "batch-job" {
		t.Errorf("templateName = %q, want batch-job", got)
	}
}

func caseFiles(t *testing.T, name string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(catalogDir, name, "testdata", "cases", "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// formatResult renders a Result as multi-document YAML, one object per
// document, each preceded by a comment with its RGD resource id.
func formatResult(res *Result) (string, error) {
	var b strings.Builder
	for _, o := range res.Objects {
		out, err := yaml.Marshal(o.Object)
		if err != nil {
			return "", err
		}
		b.WriteString("# id: " + o.ID + "\n")
		b.Write(out)
		b.WriteString("---\n")
	}
	if len(res.Status) > 0 {
		out, err := yaml.Marshal(map[string]any{"status": res.Status})
		if err != nil {
			return "", err
		}
		b.WriteString("# instance status\n")
		b.Write(out)
	}
	return b.String(), nil
}

func TestFormatResult(t *testing.T) {
	res := &Result{
		Objects: []Object{{ID: "a", Object: map[string]any{"kind": "A"}}},
		Status:  map[string]any{"x": "ok"},
	}
	got, err := formatResult(res)
	if err != nil {
		t.Fatal(err)
	}
	want := "# id: a\nkind: A\n---\n# instance status\nstatus:\n  x: ok\n"
	if got != want {
		t.Errorf("formatResult =\n%q\nwant\n%q", got, want)
	}
}

func renderCase(t *testing.T, r *RGD, path string) *Result {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := ParseInstance(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	res, err := Render(r, inst)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return res
}

func TestRGDsLintClean(t *testing.T) {
	for _, f := range rgdFiles(t) {
		t.Run(templateName(f), func(t *testing.T) {
			r, err := LoadRGD(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range Lint(r) {
				t.Error(p)
			}
		})
	}
}

func TestRGDsRenderGolden(t *testing.T) {
	update := os.Getenv("UPDATE_GOLDEN") != ""
	for _, f := range rgdFiles(t) {
		name := templateName(f)
		r, err := LoadRGD(f)
		if err != nil {
			t.Fatal(err)
		}
		cases := caseFiles(t, name)
		if len(cases) == 0 {
			t.Errorf("%s: no render cases in %s/%s/testdata/cases", name, catalogDir, name)
		}
		for _, c := range cases {
			t.Run(name+"/"+baseName(c), func(t *testing.T) {
				res := renderCase(t, r, c)
				if len(res.Cascaded) > 0 {
					t.Errorf("resources skipped only because a dependency was excluded: %v", res.Cascaded)
				}
				got, err := formatResult(res)
				if err != nil {
					t.Fatal(err)
				}
				golden := filepath.Join(catalogDir, name, "testdata", "golden", baseName(c)+".yaml")
				if update {
					if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatalf("missing golden %s (run UPDATE_GOLDEN=1 go test ./...): %v", golden, err)
				}
				if got != string(want) {
					t.Errorf("render differs from %s; review and run UPDATE_GOLDEN=1 go test ./... if intended.\n--- got ---\n%s", golden, got)
				}
			})
		}
	}
}

// Every includeWhen resource must be rendered by at least one case and
// skipped by at least one other, so each conditional is tested both ways.
func TestEveryConditionalIsCoveredBothWays(t *testing.T) {
	for _, f := range rgdFiles(t) {
		name := templateName(f)
		t.Run(name, func(t *testing.T) {
			r, err := LoadRGD(f)
			if err != nil {
				t.Fatal(err)
			}
			included, excluded := map[string]bool{}, map[string]bool{}
			for _, c := range caseFiles(t, name) {
				res := renderCase(t, r, c)
				for _, o := range res.Objects {
					included[o.ID] = true
				}
				for _, id := range res.Excluded {
					excluded[id] = true
				}
			}
			for _, res := range r.Resources {
				if len(res.IncludeWhen) == 0 {
					continue
				}
				if !included[res.ID] {
					t.Errorf("resource %q is never rendered by any case", res.ID)
				}
				if !excluded[res.ID] {
					t.Errorf("resource %q is never skipped by any case", res.ID)
				}
			}
		})
	}
}

func TestEveryWorkloadRGDOffersReleaseControls(t *testing.T) {
	// Long-running workload RGDs must expose rollout control, rollout metrics
	// and autoscaling. Scheduled and batch jobs have no rollout or live pods
	// to scrape. webservice-app provisions a repository and Argo CD apps; the
	// workload comes from the template's Helm chart; external-app only
	// registers an Argo CD Application. Image Updater stays out
	// of the templates: it only updates Helm and Kustomize Applications.
	want := map[string][]string{
		"webservice":     {"rolloutCanary", "rolloutBlueGreen", "canaryService", "podMonitor", "analysisTemplate", "hpa"},
		"worker":         {"rollout", "podMonitor", "analysisTemplate", "hpa", "scaledObject"},
		"scheduled-job":  {"cronjob"},
		"batch-job":      {"job"},
		"webservice-app": {},
		"external-app":   {},
	}
	for _, f := range rgdFiles(t) {
		name := templateName(f)
		ids, ok := want[name]
		if !ok {
			t.Errorf("%s: add the expected release resources to this test", name)
			continue
		}
		r, err := LoadRGD(f)
		if err != nil {
			t.Fatal(err)
		}
		have := map[string]bool{}
		for _, res := range r.Resources {
			have[res.ID] = true
		}
		for _, id := range ids {
			if !have[id] {
				t.Errorf("%s: missing resource %q", name, id)
			}
		}
	}
}

// Every catalog/<name>/example.yaml must be a valid instance of that
// template's RGD and render without error, so examples cannot drift from the
// schemas the READMEs document.
func TestExamplesRender(t *testing.T) {
	for _, f := range rgdFiles(t) {
		ex := filepath.Join(filepath.Dir(f), "example.yaml")
		t.Run(templateName(f), func(t *testing.T) {
			r, err := LoadRGD(f)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(ex)
			if err != nil {
				t.Fatal(err)
			}
			inst, err := ParseInstance(data)
			if err != nil {
				t.Fatal(err)
			}
			if inst.Kind != r.Kind {
				t.Fatalf("example kind %q, RGD kind %q", inst.Kind, r.Kind)
			}
			res, err := Render(r, inst)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Cascaded) > 0 {
				t.Errorf("resources skipped only because a dependency was excluded: %v", res.Cascaded)
			}
			if len(res.Objects) == 0 {
				t.Error("example rendered no objects")
			}
		})
	}
}
