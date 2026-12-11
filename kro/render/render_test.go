package render

import (
	"reflect"
	"strings"
	"testing"
)

const tinyRGD = `
apiVersion: kro.run/v1alpha1
kind: ResourceGraphDefinition
metadata:
  name: tiny
spec:
  schema:
    apiVersion: v1alpha1
    kind: Tiny
    spec:
      image: string
      replicas: integer | default=2
      port: integer | default=80
      extra:
        enabled: boolean | default=false
      labels: "object | default={}"
    status:
      serviceName: ${svc.metadata.name}
  resources:
    - id: deploy
      template:
        apiVersion: apps/v1
        kind: Deployment
        metadata:
          name: ${schema.metadata.name}
        spec:
          replicas: ${schema.spec.replicas}
          image: ${schema.spec.image + ":" + string(schema.spec.port)}
          service: ${svc.metadata.name}
    - id: svc
      template:
        apiVersion: v1
        kind: Service
        metadata:
          name: ${schema.metadata.name + "-svc"}
    - id: extra
      includeWhen:
        - ${schema.spec.extra.enabled}
      template:
        apiVersion: v1
        kind: ConfigMap
        metadata:
          name: ${schema.metadata.name}-extra
    - id: dependsOnExtra
      template:
        apiVersion: v1
        kind: ConfigMap
        metadata:
          name: ${extra.metadata.name}
`

func mustRGD(t *testing.T, doc string) *RGD {
	t.Helper()
	r, err := ParseRGD([]byte(doc))
	if err != nil {
		t.Fatalf("ParseRGD: %v", err)
	}
	return r
}

func TestDefaults(t *testing.T) {
	schema := map[string]any{
		"image":    "string",
		"replicas": "integer | default=3",
		"pull":     `string | default="IfNotPresent"`,
		"flag":     "boolean | default=true",
		"list":     "[]object | default=[]",
		"obj":      "object | default={}",
		"nested": map[string]any{
			"a": "integer | default=1",
			"b": "string",
		},
		"bare": map[string]any{"c": "string"},
	}
	got, err := Defaults(schema)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"replicas": float64(3),
		"pull":     "IfNotPresent",
		"flag":     true,
		"list":     []any{},
		"obj":      map[string]any{},
		"nested":   map[string]any{"a": float64(1)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Defaults = %#v, want %#v", got, want)
	}
}

func TestDefaultsRejectsInvalidJSON(t *testing.T) {
	_, err := Defaults(map[string]any{"x": "string | default=notjson"})
	if err == nil || !strings.Contains(err.Error(), `"x"`) {
		t.Errorf("want error naming field x, got %v", err)
	}
}

func TestMergeMaps(t *testing.T) {
	base := map[string]any{"a": float64(1), "n": map[string]any{"x": float64(1), "y": float64(2)}}
	over := map[string]any{"a": float64(9), "n": map[string]any{"y": float64(5)}, "l": []any{"z"}}
	got := MergeMaps(base, over)
	want := map[string]any{
		"a": float64(9),
		"n": map[string]any{"x": float64(1), "y": float64(5)},
		"l": []any{"z"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MergeMaps = %#v, want %#v", got, want)
	}
	if base["a"] != float64(1) || base["n"].(map[string]any)["y"] != float64(2) {
		t.Errorf("MergeMaps mutated base: %#v", base)
	}
}

func TestParseRGD(t *testing.T) {
	r := mustRGD(t, tinyRGD)
	if r.Name != "tiny" || r.Kind != "Tiny" || len(r.Resources) != 4 {
		t.Errorf("unexpected RGD: name=%q kind=%q resources=%d", r.Name, r.Kind, len(r.Resources))
	}
	if _, err := ParseRGD([]byte("metadata:\n  name: x\n")); err == nil {
		t.Error("want error for RGD without schema kind")
	}
}

func TestLoadRGDMissingFile(t *testing.T) {
	if _, err := LoadRGD("does-not-exist.yaml"); err == nil {
		t.Error("want error for missing file")
	}
}

func TestParseInstance(t *testing.T) {
	inst, err := ParseInstance([]byte("kind: Tiny\nmetadata:\n  name: a\nspec:\n  image: nginx\n"))
	if err != nil {
		t.Fatal(err)
	}
	if inst.Kind != "Tiny" || inst.Name != "a" || inst.Namespace != "default" || inst.Spec["image"] != "nginx" {
		t.Errorf("unexpected instance: %+v", inst)
	}
	if _, err := ParseInstance([]byte("kind: Tiny\n")); err == nil {
		t.Error("want error when metadata.name is missing")
	}
}

func TestSplitExpressions(t *testing.T) {
	tests := []struct {
		in   string
		want []segment
	}{
		{"plain", []segment{{text: "plain"}}},
		{"${a.b}", []segment{{text: "a.b", isExpr: true}}},
		{"x-${a}-y", []segment{{text: "x-"}, {text: "a", isExpr: true}, {text: "-y"}}},
		{`${a == "}" ? 1 : 2}`, []segment{{text: `a == "}" ? 1 : 2`, isExpr: true}}},
		{`${c ? {"k": 1} : {}}`, []segment{{text: `c ? {"k": 1} : {}`, isExpr: true}}},
		{"${a}${b}", []segment{{text: "a", isExpr: true}, {text: "b", isExpr: true}}},
	}
	for _, tt := range tests {
		got, err := splitExpressions(tt.in)
		if err != nil {
			t.Errorf("%q: %v", tt.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q: got %#v, want %#v", tt.in, got, tt.want)
		}
	}
	if _, err := splitExpressions("${a"); err == nil {
		t.Error("want error for unterminated expression")
	}
}

func TestReferencedIDs(t *testing.T) {
	ids := map[string]bool{"svc": true, "deploy": true}
	got := referencedIDs(`svc.metadata.name + "deploy" + schema.svc + deploy.x`, ids)
	want := []string{"deploy", "svc"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("referencedIDs = %v, want %v (string literals and field names must not count)", got, want)
	}
}

func TestNormalizeForCEL(t *testing.T) {
	got := normalizeForCEL(map[string]any{
		"i": float64(3), "f": 1.5, "l": []any{float64(2)}, "s": "x",
	}).(map[string]any)
	if got["i"] != int64(3) || got["f"] != 1.5 || got["l"].([]any)[0] != int64(2) || got["s"] != "x" {
		t.Errorf("normalizeForCEL = %#v", got)
	}
}

func TestStringify(t *testing.T) {
	if stringify(float64(80)) != "80" || stringify(1.5) != "1.5" || stringify("a") != "a" || stringify(true) != "true" {
		t.Error("stringify produced unexpected text")
	}
}

func TestRenderDefaultsAndTypes(t *testing.T) {
	r := mustRGD(t, tinyRGD)
	inst := &Instance{Kind: "Tiny", Name: "app", Namespace: "ns", Spec: map[string]any{"image": "nginx"}}
	res, err := Render(r, inst)
	if err != nil {
		t.Fatal(err)
	}
	deploy, ok := res.Get("deploy")
	if !ok {
		t.Fatal("deploy not rendered")
	}
	spec := deploy["spec"].(map[string]any)
	if spec["replicas"] != float64(2) {
		t.Errorf("replicas = %#v, want number 2 from default", spec["replicas"])
	}
	if spec["image"] != "nginx:80" {
		t.Errorf("image = %#v, want interpolated string", spec["image"])
	}
	if spec["service"] != "app-svc" {
		t.Errorf("service = %#v, want value from another resource", spec["service"])
	}
	if res.Status["serviceName"] != "app-svc" {
		t.Errorf("status = %#v", res.Status)
	}
}

func TestRenderIncludeWhenAndCascade(t *testing.T) {
	r := mustRGD(t, tinyRGD)
	off := &Instance{Kind: "Tiny", Name: "app", Spec: map[string]any{"image": "i"}}
	res, err := Render(r, off)
	if err != nil {
		t.Fatal(err)
	}
	if res.Has("extra") || !reflect.DeepEqual(res.Excluded, []string{"extra"}) {
		t.Errorf("extra should be excluded: excluded=%v", res.Excluded)
	}
	if res.Has("dependsOnExtra") || !reflect.DeepEqual(res.Cascaded, []string{"dependsOnExtra"}) {
		t.Errorf("dependsOnExtra should cascade: cascaded=%v", res.Cascaded)
	}

	on := &Instance{Kind: "Tiny", Name: "app", Spec: map[string]any{"image": "i", "extra": map[string]any{"enabled": true}}}
	res, err = Render(r, on)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Has("extra") || !res.Has("dependsOnExtra") || len(res.Excluded)+len(res.Cascaded) != 0 {
		t.Errorf("all resources should render: excluded=%v cascaded=%v", res.Excluded, res.Cascaded)
	}
	dep, _ := res.Get("dependsOnExtra")
	if dep["metadata"].(map[string]any)["name"] != "app-extra" {
		t.Errorf("dependsOnExtra name = %#v", dep["metadata"])
	}
}

func TestRenderPreservesRGDOrder(t *testing.T) {
	r := mustRGD(t, tinyRGD)
	res, err := Render(r, &Instance{Kind: "Tiny", Name: "a", Spec: map[string]any{"image": "i", "extra": map[string]any{"enabled": true}}})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, o := range res.Objects {
		ids = append(ids, o.ID)
	}
	// deploy references svc (declared after it) but output keeps RGD order.
	if want := []string{"deploy", "svc", "extra", "dependsOnExtra"}; !reflect.DeepEqual(ids, want) {
		t.Errorf("order = %v, want %v", ids, want)
	}
}

func TestRenderErrors(t *testing.T) {
	r := mustRGD(t, tinyRGD)
	if _, err := Render(r, &Instance{Kind: "Other", Name: "a"}); err == nil {
		t.Error("want error for kind mismatch")
	}

	nonBool := mustRGD(t, strings.Replace(tinyRGD, "${schema.spec.extra.enabled}", "${schema.spec.replicas}", 1))
	if _, err := Render(nonBool, &Instance{Kind: "Tiny", Name: "a", Spec: map[string]any{"image": "i"}}); err == nil ||
		!strings.Contains(err.Error(), "want bool") {
		t.Errorf("want non-bool includeWhen error, got %v", err)
	}

	missing := mustRGD(t, strings.Replace(tinyRGD, "${schema.spec.image + \":\" + string(schema.spec.port)}", "${schema.spec.nope.deeper}", 1))
	if _, err := Render(missing, &Instance{Kind: "Tiny", Name: "a", Spec: map[string]any{"image": "i"}}); err == nil {
		t.Error("want error for expression over a missing field")
	}
}

func TestRenderCycle(t *testing.T) {
	doc := `
kind: ResourceGraphDefinition
metadata: {name: cyc}
spec:
  schema:
    kind: Cyc
    spec: {}
  resources:
    - id: a
      template: {name: "${b.name}"}
    - id: b
      template: {name: "${a.name}"}
`
	_, err := Render(mustRGD(t, doc), &Instance{Kind: "Cyc", Name: "x"})
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("want cycle error, got %v", err)
	}
}

func TestRenderIntegerMath(t *testing.T) {
	doc := `
kind: ResourceGraphDefinition
metadata: {name: m}
spec:
  schema:
    kind: M
    spec:
      min: integer | default=10
  resources:
    - id: hpa
      template:
        floor: "${schema.spec.min > 1 ? int(double(schema.spec.min) * 0.8) : 1}"
`
	res, err := Render(mustRGD(t, doc), &Instance{Kind: "M", Name: "x"})
	if err != nil {
		t.Fatal(err)
	}
	obj, _ := res.Get("hpa")
	if obj["floor"] != float64(8) {
		t.Errorf("floor = %#v, want 8", obj["floor"])
	}
}

func TestLintCleanRGD(t *testing.T) {
	if got := Lint(mustRGD(t, tinyRGD)); len(got) != 0 {
		t.Errorf("tiny RGD should lint clean, got %v", got)
	}
}

func TestLintFindsProblems(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(string) string
		wantMsg string
	}{
		{"unknown schema path", func(s string) string { return strings.Replace(s, "schema.spec.replicas", "schema.spec.replicaz", 1) }, "schema.spec.replicaz is not defined"},
		{"field of a scalar", func(s string) string {
			return strings.Replace(s, "schema.spec.replicas}", "schema.spec.replicas.x}", 1)
		}, "has no field"},
		{"duplicate id", func(s string) string { return strings.Replace(s, "id: svc", "id: deploy", 1) }, "duplicate resource id"},
		{"bad includeWhen", func(s string) string { return strings.Replace(s, "${schema.spec.extra.enabled}", "true", 1) }, "must be a single ${...}"},
		{"does not compile", func(s string) string {
			return strings.Replace(s, `schema.metadata.name + "-svc"`, `schema.metadata.name +`, 1)
		}, "does not compile"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Lint(mustRGD(t, tt.mutate(tinyRGD)))
			if !strings.Contains(strings.Join(got, "\n"), tt.wantMsg) {
				t.Errorf("want a problem containing %q, got %v", tt.wantMsg, got)
			}
		})
	}
}

func TestLintReportsCycle(t *testing.T) {
	doc := `
kind: ResourceGraphDefinition
metadata: {name: cyc}
spec:
  schema: {kind: Cyc, spec: {}}
  resources:
    - id: a
      template: {name: "${b.name}"}
    - id: b
      template: {name: "${a.name}"}
`
	if got := Lint(mustRGD(t, doc)); !strings.Contains(strings.Join(got, "\n"), "cycle") {
		t.Errorf("want cycle problem, got %v", got)
	}
}

func TestCheckSchemaPathAllowsFreeFormObjects(t *testing.T) {
	schema := map[string]any{"resources": "object | default={}", "list": "[]object | default=[]"}
	if msg := checkSchemaPath(schema, "resources.limits.cpu"); msg != "" {
		t.Errorf("free-form object should allow deeper paths, got %q", msg)
	}
	if msg := checkSchemaPath(schema, "list.0"); msg != "" {
		t.Errorf("list should allow deeper paths, got %q", msg)
	}
}

func TestResultHasGet(t *testing.T) {
	r := &Result{Objects: []Object{{ID: "a", Object: map[string]any{"k": "v"}}}}
	if !r.Has("a") || r.Has("b") {
		t.Error("Has returned wrong answers")
	}
	if o, ok := r.Get("a"); !ok || o["k"] != "v" {
		t.Error("Get returned wrong object")
	}
	if _, ok := r.Get("b"); ok {
		t.Error("Get(b) should miss")
	}
}

const collectionRGD = `
kind: ResourceGraphDefinition
metadata: {name: coll}
spec:
  schema:
    kind: Coll
    spec:
      disks: "[]object | default=[]"
      inits: "map[string]object | default={}"
      probe: boolean | default=true
  resources:
    - id: pvcs
      forEach:
        - disk: ${schema.spec.disks}
      template:
        kind: PersistentVolumeClaim
        metadata:
          name: ${schema.metadata.name + "-" + disk.name}
        spec: >-
          ${{"size": disk.?size.orValue("1Gi"), ?"storageClassName": disk.?class}}
    - id: pod
      template:
        kind: Pod
        metadata:
          name: ${schema.metadata.name}
        spec:
          claims: ${pvcs.map(p, p.metadata.name)}
          initContainers: ${schema.spec.inits.map(k, k).sort()}
          container: >-
            ${{"name": "c", ?"probe": schema.spec.probe ? optional.of("http") : optional.none()}}
`

func TestRenderForEachAndOptionals(t *testing.T) {
	r := mustRGD(t, collectionRGD)
	if p := Lint(r); len(p) != 0 {
		t.Fatalf("lint: %v", p)
	}
	res, err := Render(r, &Instance{Kind: "Coll", Name: "a", Spec: map[string]any{
		"disks": []any{map[string]any{"name": "x", "class": "fast"}, map[string]any{"name": "y", "size": "5Gi"}},
		"inits": map[string]any{"b": map[string]any{}, "a": map[string]any{}, "c": map[string]any{}},
		"probe": false,
	}})
	if err != nil {
		t.Fatal(err)
	}
	var pvcs []map[string]any
	for _, o := range res.Objects {
		if o.ID == "pvcs" {
			pvcs = append(pvcs, o.Object["spec"].(map[string]any))
		}
	}
	want := []map[string]any{{"size": "1Gi", "storageClassName": "fast"}, {"size": "5Gi"}}
	if !reflect.DeepEqual(pvcs, want) {
		t.Errorf("pvc specs = %v, want %v", pvcs, want)
	}
	pod, _ := res.Get("pod")
	spec := pod["spec"].(map[string]any)
	if got := spec["claims"]; !reflect.DeepEqual(got, []any{"a-x", "a-y"}) {
		t.Errorf("claims = %v (a later resource must see the collection as a list)", got)
	}
	if got := spec["initContainers"]; !reflect.DeepEqual(got, []any{"a", "b", "c"}) {
		t.Errorf("initContainers = %v, want sorted keys", got)
	}
	if got := spec["container"]; !reflect.DeepEqual(got, map[string]any{"name": "c"}) {
		t.Errorf("container = %v, want probe omitted", got)
	}

	empty, err := Render(r, &Instance{Kind: "Coll", Name: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Has("pvcs") || len(empty.Excluded) != 0 {
		t.Errorf("an empty forEach renders no objects and is not excluded: has=%v excluded=%v", empty.Has("pvcs"), empty.Excluded)
	}
}

func TestLintChecksForEach(t *testing.T) {
	bad := mustRGD(t, strings.Replace(collectionRGD, "disk.?size", "nope.?size", 1))
	if p := Lint(bad); len(p) == 0 || !strings.Contains(strings.Join(p, "\n"), "nope") {
		t.Errorf("want an undeclared-variable problem, got %v", p)
	}
	notExpr := mustRGD(t, strings.Replace(collectionRGD, "disk: ${schema.spec.disks}", "disk: plain", 1))
	if p := Lint(notExpr); len(p) == 0 || !strings.Contains(strings.Join(p, "\n"), "forEach") {
		t.Errorf("want a forEach problem, got %v", p)
	}
}
