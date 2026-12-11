package render

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var schemaPathRe = regexp.MustCompile(`\bschema\.spec((?:\.[A-Za-z_]\w*)+)`)

// Lint statically checks an RGD without an instance: unique resource ids,
// resource templates that parse, expressions that compile, includeWhen entries
// that are ${...} expressions, and schema.spec.* references that exist in the
// schema. It returns one message per problem, sorted.
func Lint(r *RGD) []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	seen := map[string]bool{}
	ids := make([]string, 0, len(r.Resources))
	for _, res := range r.Resources {
		if res.ID == "" {
			add("resource with empty id")
			continue
		}
		if seen[res.ID] {
			add("duplicate resource id %q", res.ID)
		}
		seen[res.ID] = true
		ids = append(ids, res.ID)
	}

	env, err := newEnv(ids)
	if err != nil {
		return append(problems, fmt.Sprintf("cel env: %v", err))
	}

	check := func(where string, exprs []string, iterators ...string) {
		env := env
		if len(iterators) > 0 {
			var err error
			if env, err = newEnv(ids, iterators...); err != nil {
				add("%s: cel env: %v", where, err)
				return
			}
		}
		for _, ex := range exprs {
			if _, iss := env.Compile(ex); iss.Err() != nil {
				add("%s: expression %q does not compile: %v", where, ex, iss.Err())
			}
			for _, path := range schemaPaths(ex) {
				if msg := checkSchemaPath(r.SchemaSpec, path); msg != "" {
					add("%s: expression %q: %s", where, ex, msg)
				}
			}
		}
	}

	for _, res := range r.Resources {
		exprs, err := collectExpressions(res.Template)
		if err != nil {
			add("resource %q: %v", res.ID, err)
			continue
		}
		names, iterExprs, err := res.Iterators()
		if err != nil {
			add("resource %q: %v", res.ID, err)
			continue
		}
		for i, ex := range iterExprs {
			segs, err := splitExpressions(ex)
			if err != nil || len(segs) != 1 || !segs[0].isExpr {
				add("resource %q: forEach %s %q must be a single ${...} expression", res.ID, names[i], ex)
				continue
			}
			check("resource "+res.ID+" forEach", []string{segs[0].text})
		}
		check("resource "+res.ID, exprs, names...)
		for _, cond := range res.IncludeWhen {
			segs, err := splitExpressions(cond)
			if err != nil || len(segs) != 1 || !segs[0].isExpr {
				add("resource %q: includeWhen %q must be a single ${...} expression", res.ID, cond)
				continue
			}
			check("resource "+res.ID+" includeWhen", []string{segs[0].text})
		}
	}
	if len(r.Status) > 0 {
		exprs, err := collectExpressions(r.Status)
		if err != nil {
			add("status: %v", err)
		} else {
			check("status", exprs)
		}
	}
	if _, _, err := orderResources(r); err != nil {
		add("%v", err)
	}
	sort.Strings(problems)
	return problems
}

// schemaPaths returns the dotted schema.spec.* paths referenced by expr.
func schemaPaths(expr string) []string {
	stripped := stringLitRe.ReplaceAllString(expr, `""`)
	var out []string
	for _, m := range schemaPathRe.FindAllStringSubmatch(stripped, -1) {
		out = append(out, strings.TrimPrefix(m[1], "."))
	}
	return out
}

// checkSchemaPath reports why path does not exist in the SimpleSchema spec, or
// "" when it does. Paths may continue past free-form object and list leaves.
func checkSchemaPath(schema map[string]any, path string) string {
	var node any = schema
	parts := strings.Split(path, ".")
	for i, part := range parts {
		switch n := node.(type) {
		case map[string]any:
			next, ok := n[part]
			if !ok {
				return fmt.Sprintf("schema.spec.%s is not defined in the schema", strings.Join(parts[:i+1], "."))
			}
			node = next
		case string:
			if strings.HasPrefix(n, "object") || strings.HasPrefix(n, "[]") || strings.HasPrefix(n, "map") {
				return ""
			}
			return fmt.Sprintf("schema.spec.%s is a %s, it has no field %q", strings.Join(parts[:i], "."), strings.SplitN(n, " ", 2)[0], part)
		default:
			return ""
		}
	}
	return ""
}
