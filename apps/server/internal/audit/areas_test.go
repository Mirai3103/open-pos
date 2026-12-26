package audit

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type webEventType struct {
	Type string `json:"type"`
	Area string `json:"area"`
}

// TestAreaOfMapsEveryDeclaredEventType walks every Go file under the internal
// root and checks that each event-type constant the server declares belongs to
// a business area. The registry is checked too: a newly declared type that is
// missing from it would be invisible to the area filter and the web label list.
func TestAreaOfMapsEveryDeclaredEventType(t *testing.T) {
	declared := declaredEventTypes(t)
	if len(declared) == 0 {
		t.Fatal("no event-type constants found; the walk is broken")
	}

	known := make(map[string]bool)
	for _, typ := range knownEventTypes() {
		known[typ] = true
	}

	for _, typ := range declared {
		if typ == "PROBE_DONE" || strings.HasPrefix(typ, "probe.") {
			continue // Test-only types are exempt.
		}
		if got := AreaOf(typ); got == AreaOther {
			t.Errorf("AreaOf(%q) = %q, want a business area", typ, got)
		}
		if strings.HasSuffix(typ, ".") {
			continue // A prefix constant rather than a type.
		}
		if !known[typ] {
			t.Errorf("event type %q is mapped but missing from the registry used by EventTypesIn and the web JSON", typ)
		}
	}
}

// TestAreaOfBusinessMeaning pins the judgement calls in the hand-kept map.
func TestAreaOfBusinessMeaning(t *testing.T) {
	cases := map[string]Area{
		"CHECK_SETTLED":                 AreaSales,
		"CHECK_CHARGE_ADJUSTED":         AreaSales,
		"TABLE_ASSIGNMENT_CREATED":      AreaSales,
		"TABLE_RENAMED":                 AreaTables,
		"SALES_SHIFT_OPENED":            AreaShift,
		"CASH_MOVEMENT_RECORDED":        AreaShift,
		"catalog.item.repriced":         AreaCatalog,
		"features.authorization_denied": AreaStore,
		"sales.authorization_denied":    AreaSales,
		"audit.authorization_denied":    AreaStaff,
		"reports.authorization_denied":  AreaStaff,
		"X_UNKNOWN":                     AreaOther,
	}

	for eventType, want := range cases {
		if got := AreaOf(eventType); got != want {
			t.Errorf("AreaOf(%q) = %q, want %q", eventType, got, want)
		}
	}
}

// TestWebEventTypesFileInSync keeps the checked-in JSON registry in step with
// the Go map. Run with UPDATE_AUDIT_TYPES=1 to rewrite the file.
func TestWebEventTypesFileInSync(t *testing.T) {
	entries := make([]webEventType, 0, 64)
	for _, typ := range knownEventTypes() {
		entries = append(entries, webEventType{Type: typ, Area: string(AreaOf(typ))})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Type < entries[j].Type })

	want, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		t.Fatalf("marshal event types: %v", err)
	}
	want = append(want, '\n')

	path := filepath.Join("..", "..", "..", "web", "src", "features", "history", "lib", "audit-event-types.json")
	if os.Getenv("UPDATE_AUDIT_TYPES") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create web lib dir: %v", err)
		}
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		return
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v (run UPDATE_AUDIT_TYPES=1 go test ./internal/audit/ -run TestWebEventTypesFileInSync)", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is out of date; run UPDATE_AUDIT_TYPES=1 go test ./internal/audit/ -run TestWebEventTypesFileInSync", path)
	}
}

// declaredEventTypes returns every string value bound to a constant whose name
// starts with "Event", across the internal tree except the generated sqlc
// package and test fixtures.
func declaredEventTypes(t *testing.T) []string {
	t.Helper()

	fset := token.NewFileSet()
	var types []string

	err := filepath.WalkDir("..", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "sqlc", "vendor", "testdata", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				valueSpec, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range valueSpec.Names {
					if !strings.HasPrefix(name.Name, "Event") || i >= len(valueSpec.Values) {
						continue
					}
					lit, ok := valueSpec.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					value, err := strconv.Unquote(lit.Value)
					if err != nil {
						t.Fatalf("%s: unquote %s: %v", fset.Position(lit.Pos()), lit.Value, err)
					}
					types = append(types, value)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk event types: %v", err)
	}
	return types
}
