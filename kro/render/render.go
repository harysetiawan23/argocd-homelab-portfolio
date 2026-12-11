package render

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types/ref"
	"github.com/google/cel-go/ext"
	"google.golang.org/protobuf/types/known/structpb"
	"sigs.k8s.io/yaml"
)

// Instance is a custom resource of the kind an RGD defines.
type Instance struct {
	Kind      string
	Name      string
	Namespace string
	Spec      map[string]any
}

// ParseInstance parses an instance manifest (apiVersion, kind, metadata, spec).
func ParseInstance(data []byte) (*Instance, error) {
	var raw struct {
		Kind     string `json:"kind"`
		Metadata struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
		Spec map[string]any `json:"spec"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse instance: %w", err)
	}
	if raw.Kind == "" || raw.Metadata.Name == "" {
		return nil, fmt.Errorf("parse instance: kind and metadata.name are required")
	}
	if raw.Metadata.Namespace == "" {
		raw.Metadata.Namespace = "default"
	}
	return &Instance{Kind: raw.Kind, Name: raw.Metadata.Name, Namespace: raw.Metadata.Namespace, Spec: raw.Spec}, nil
}

// Object is one rendered resource.
type Object struct {
	ID     string
	Object map[string]any
}

// Result is the outcome of rendering an instance.
type Result struct {
	// Objects are the included resources in RGD order.
	Objects []Object
	// Excluded lists resource ids skipped because includeWhen was false.
	Excluded []string
	// Cascaded lists resource ids skipped only because a resource they depend on was excluded.
	Cascaded []string
	// Status is the evaluated schema.status projection.
	Status map[string]any
}

// Has reports whether the resource id was rendered.
func (r *Result) Has(id string) bool {
	for _, o := range r.Objects {
		if o.ID == id {
			return true
		}
	}
	return false
}

// Get returns the rendered object for id.
func (r *Result) Get(id string) (map[string]any, bool) {
	for _, o := range r.Objects {
		if o.ID == id {
			return o.Object, true
		}
	}
	return nil, false
}

// segment is a literal or ${...} expression part of a template string.
type segment struct {
	text   string
	isExpr bool
}

// splitExpressions splits s into literal and ${...} expression segments. Braces
// inside CEL string literals do not end an expression.
func splitExpressions(s string) ([]segment, error) {
	var segs []segment
	for len(s) > 0 {
		i := strings.Index(s, "${")
		if i < 0 {
			segs = append(segs, segment{text: s})
			break
		}
		if i > 0 {
			segs = append(segs, segment{text: s[:i]})
		}
		end, err := closingBrace(s, i+2)
		if err != nil {
			return nil, err
		}
		segs = append(segs, segment{text: strings.TrimSpace(s[i+2 : end]), isExpr: true})
		s = s[end+1:]
	}
	return segs, nil
}

// closingBrace returns the index of the "}" closing an expression whose body starts at start.
func closingBrace(s string, start int) (int, error) {
	depth := 0
	var quote byte
	for i := start; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			if depth == 0 {
				return i, nil
			}
			depth--
		}
	}
	return 0, fmt.Errorf("unterminated ${ in %q", s)
}

var (
	stringLitRe = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'`)
	identRe     = regexp.MustCompile(`(^|[^.\w])([A-Za-z_]\w*)`)
)

// referencedIDs returns which of ids are referenced as top-level identifiers in expr.
func referencedIDs(expr string, ids map[string]bool) []string {
	stripped := stringLitRe.ReplaceAllString(expr, `""`)
	seen := map[string]bool{}
	var out []string
	for _, m := range identRe.FindAllStringSubmatch(stripped, -1) {
		if ids[m[2]] && !seen[m[2]] {
			seen[m[2]] = true
			out = append(out, m[2])
		}
	}
	sort.Strings(out)
	return out
}

// collectExpressions returns every ${...} expression found in the strings of v.
func collectExpressions(v any) ([]string, error) {
	var out []string
	var walk func(any) error
	walk = func(n any) error {
		switch t := n.(type) {
		case string:
			segs, err := splitExpressions(t)
			if err != nil {
				return err
			}
			for _, sg := range segs {
				if sg.isExpr {
					out = append(out, sg.text)
				}
			}
		case map[string]any:
			for _, c := range t {
				if err := walk(c); err != nil {
					return err
				}
			}
		case []any:
			for _, c := range t {
				if err := walk(c); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return out, walk(v)
}

// newEnv declares schema, every resource id and any forEach iterator names as
// dynamic variables. Like kro, it enables optional field syntax (?"k": v,
// x.?y.orValue(d)) and the lists and strings extensions (e.g. sort()).
func newEnv(ids []string, iterators ...string) (*cel.Env, error) {
	opts := []cel.EnvOption{
		cel.OptionalTypes(),
		ext.Lists(),
		ext.Strings(),
		cel.Variable("schema", cel.DynType),
	}
	for _, id := range append(append([]string{}, ids...), iterators...) {
		opts = append(opts, cel.Variable(id, cel.DynType))
	}
	return cel.NewEnv(opts...)
}

// normalizeForCEL converts integral float64 values (how JSON numbers decode) to
// int64, matching the integers kro sees from the API server.
func normalizeForCEL(v any) any {
	switch t := v.(type) {
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1<<53 {
			return int64(t)
		}
		return t
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, c := range t {
			out[k] = normalizeForCEL(c)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, c := range t {
			out[i] = normalizeForCEL(c)
		}
		return out
	}
	return v
}

func toNative(v ref.Val) (any, error) {
	pb, err := v.ConvertToNative(reflect.TypeOf(&structpb.Value{}))
	if err != nil {
		return nil, err
	}
	return pb.(*structpb.Value).AsInterface(), nil
}

func evalExpr(env *cel.Env, expr string, activation map[string]any) (any, error) {
	ast, iss := env.Compile(expr)
	if iss.Err() != nil {
		return nil, fmt.Errorf("compile %q: %w", expr, iss.Err())
	}
	prg, err := env.Program(ast)
	if err != nil {
		return nil, fmt.Errorf("program %q: %w", expr, err)
	}
	out, _, err := prg.Eval(activation)
	if err != nil {
		return nil, fmt.Errorf("eval %q: %w", expr, err)
	}
	return toNative(out)
}

func stringify(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == math.Trunc(t) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

type evaluator struct {
	env        *cel.Env
	activation map[string]any
}

// evalString evaluates a template string. A string that is exactly one
// expression keeps the expression's type; mixed strings are interpolated.
func (e *evaluator) evalString(s string) (any, error) {
	segs, err := splitExpressions(s)
	if err != nil {
		return nil, err
	}
	if len(segs) == 1 && segs[0].isExpr {
		return evalExpr(e.env, segs[0].text, e.activation)
	}
	var b strings.Builder
	for _, sg := range segs {
		if !sg.isExpr {
			b.WriteString(sg.text)
			continue
		}
		v, err := evalExpr(e.env, sg.text, e.activation)
		if err != nil {
			return nil, err
		}
		b.WriteString(stringify(v))
	}
	return b.String(), nil
}

func (e *evaluator) evalNode(n any) (any, error) {
	switch t := n.(type) {
	case string:
		return e.evalString(t)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, c := range t {
			v, err := e.evalNode(c)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, c := range t {
			v, err := e.evalNode(c)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	}
	return n, nil
}

// resourceDeps returns, per resource id, the other resource ids it references
// in its includeWhen and template expressions.
func resourceDeps(r *RGD) (map[string][]string, error) {
	ids := map[string]bool{}
	for _, res := range r.Resources {
		ids[res.ID] = true
	}
	deps := map[string][]string{}
	for _, res := range r.Resources {
		exprs, err := collectExpressions(res.Template)
		if err != nil {
			return nil, fmt.Errorf("resource %q: %w", res.ID, err)
		}
		_, iterExprs, err := res.Iterators()
		if err != nil {
			return nil, fmt.Errorf("resource %q: %w", res.ID, err)
		}
		for _, w := range append(append([]string{}, res.IncludeWhen...), iterExprs...) {
			more, err := collectExpressions(w)
			if err != nil {
				return nil, fmt.Errorf("resource %q includeWhen/forEach: %w", res.ID, err)
			}
			exprs = append(exprs, more...)
		}
		seen := map[string]bool{}
		for _, ex := range exprs {
			for _, id := range referencedIDs(ex, ids) {
				if id != res.ID && !seen[id] {
					seen[id] = true
					deps[res.ID] = append(deps[res.ID], id)
				}
			}
		}
		sort.Strings(deps[res.ID])
	}
	return deps, nil
}

// orderResources returns resource indexes in dependency order, keeping RGD
// order among independent resources.
func orderResources(r *RGD) ([]int, map[string][]string, error) {
	deps, err := resourceDeps(r)
	if err != nil {
		return nil, nil, err
	}
	done := map[string]bool{}
	var order []int
	for len(order) < len(r.Resources) {
		progressed := false
		for i, res := range r.Resources {
			if done[res.ID] {
				continue
			}
			ready := true
			for _, d := range deps[res.ID] {
				if !done[d] {
					ready = false
					break
				}
			}
			if ready {
				done[res.ID] = true
				order = append(order, i)
				progressed = true
			}
		}
		if !progressed {
			return nil, nil, fmt.Errorf("dependency cycle between resources")
		}
	}
	return order, deps, nil
}

// Render evaluates the RGD for an instance: defaults are applied, includeWhen
// conditions decide which resources exist, and each included template is
// evaluated in dependency order. A resource that depends on an excluded
// resource is skipped too and reported in Result.Cascaded.
func Render(r *RGD, inst *Instance) (*Result, error) {
	if inst.Kind != r.Kind {
		return nil, fmt.Errorf("instance kind %q does not match RGD kind %q", inst.Kind, r.Kind)
	}
	defaults, err := Defaults(r.SchemaSpec)
	if err != nil {
		return nil, err
	}
	spec := MergeMaps(defaults, inst.Spec)

	ids := make([]string, 0, len(r.Resources))
	for _, res := range r.Resources {
		ids = append(ids, res.ID)
	}
	env, err := newEnv(ids)
	if err != nil {
		return nil, err
	}
	order, deps, err := orderResources(r)
	if err != nil {
		return nil, err
	}

	activation := map[string]any{
		"schema": normalizeForCEL(map[string]any{
			"spec":     spec,
			"metadata": map[string]any{"name": inst.Name, "namespace": inst.Namespace},
		}),
	}
	ev := &evaluator{env: env, activation: activation}
	rendered := map[string][]map[string]any{}
	skipped := map[string]bool{}
	res := &Result{}

	for _, idx := range order {
		resource := r.Resources[idx]
		if d := firstSkipped(deps[resource.ID], skipped); d != "" {
			skipped[resource.ID] = true
			res.Cascaded = append(res.Cascaded, resource.ID)
			continue
		}
		include := true
		for _, cond := range resource.IncludeWhen {
			v, err := ev.evalString(cond)
			if err != nil {
				return nil, fmt.Errorf("resource %q includeWhen: %w", resource.ID, err)
			}
			b, ok := v.(bool)
			if !ok {
				return nil, fmt.Errorf("resource %q includeWhen %q is %T, want bool", resource.ID, cond, v)
			}
			include = include && b
		}
		if !include {
			skipped[resource.ID] = true
			res.Excluded = append(res.Excluded, resource.ID)
			continue
		}
		if len(resource.ForEach) == 0 {
			obj, err := renderTemplate(ev, resource)
			if err != nil {
				return nil, err
			}
			rendered[resource.ID] = []map[string]any{obj}
			activation[resource.ID] = normalizeForCEL(obj)
			continue
		}
		objs, err := renderCollection(ev, ids, resource)
		if err != nil {
			return nil, err
		}
		rendered[resource.ID] = objs
		list := make([]any, len(objs))
		for i, o := range objs {
			list[i] = o
		}
		activation[resource.ID] = normalizeForCEL(list)
	}

	for _, resource := range r.Resources {
		for _, obj := range rendered[resource.ID] {
			res.Objects = append(res.Objects, Object{ID: resource.ID, Object: obj})
		}
	}
	sort.Strings(res.Excluded)
	sort.Strings(res.Cascaded)

	if len(r.Status) > 0 {
		v, err := ev.evalNode(r.Status)
		if err != nil {
			return nil, fmt.Errorf("status: %w", err)
		}
		res.Status, _ = v.(map[string]any)
	}
	return res, nil
}

func renderTemplate(ev *evaluator, resource Resource) (map[string]any, error) {
	v, err := ev.evalNode(resource.Template)
	if err != nil {
		return nil, fmt.Errorf("resource %q: %w", resource.ID, err)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("resource %q: template did not render to an object", resource.ID)
	}
	return obj, nil
}

// renderCollection renders a forEach resource once per combination of its
// iterator values (the cartesian product, in list order), as kro does. An
// empty list yields no objects.
func renderCollection(ev *evaluator, ids []string, resource Resource) ([]map[string]any, error) {
	names, exprs, err := resource.Iterators()
	if err != nil {
		return nil, fmt.Errorf("resource %q: %w", resource.ID, err)
	}
	env, err := newEnv(ids, names...)
	if err != nil {
		return nil, err
	}
	combos := [][]any{{}}
	for i, expr := range exprs {
		v, err := ev.evalString(expr)
		if err != nil {
			return nil, fmt.Errorf("resource %q forEach %s: %w", resource.ID, names[i], err)
		}
		items, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("resource %q forEach %s is %T, want a list", resource.ID, names[i], v)
		}
		var next [][]any
		for _, c := range combos {
			for _, it := range items {
				next = append(next, append(append([]any{}, c...), it))
			}
		}
		combos = next
	}
	var out []map[string]any
	for _, c := range combos {
		act := make(map[string]any, len(ev.activation)+len(names))
		for k, v := range ev.activation {
			act[k] = v
		}
		for i, name := range names {
			act[name] = normalizeForCEL(c[i])
		}
		obj, err := renderTemplate(&evaluator{env: env, activation: act}, resource)
		if err != nil {
			return nil, err
		}
		out = append(out, obj)
	}
	return out, nil
}

func firstSkipped(deps []string, skipped map[string]bool) string {
	for _, d := range deps {
		if skipped[d] {
			return d
		}
	}
	return ""
}
