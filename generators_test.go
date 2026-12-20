package handlers_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/epistemer/genx/genxtest"
	"github.com/epistemer/handlers/internal/routesv1"
)

var updateGoldens = flag.Bool("update", false, "update generator golden files")

func TestGeneratorsGolden(t *testing.T) {
	inputs, err := filepath.Glob(filepath.Join("testdata", "generators", "*.routes.json"))
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(inputs)
	if len(inputs) == 0 {
		t.Fatal("no testdata/generators/*.routes.json files found")
	}

	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/epistemer/i18n").Output()
	if err != nil {
		t.Fatalf("go list i18n dir: %v", err)
	}
	i18nDir := strings.TrimSpace(string(out))

	for _, inPath := range inputs {
		name := strings.TrimSuffix(filepath.Base(inPath), ".routes.json")
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(inPath)
			if err != nil {
				t.Fatal(err)
			}
			var decoded any
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatal(err)
			}
			if err := routesv1.Check(decoded); err != nil {
				t.Fatalf("routesv1.Check(%s): %v", inPath, err)
			}

			in := genxtest.Input{Path: inPath}
			routesFiles := genxtest.Render(t, ".", "routes", in)
			labelsFiles := genxtest.Render(t, ".", "labels", in)
			permFiles := genxtest.Render(t, ".", "permissions", in)

			// Second render must produce the exact same bytes.
			routesFiles2 := genxtest.Render(t, ".", "routes", in)
			labelsFiles2 := genxtest.Render(t, ".", "labels", in)
			permFiles2 := genxtest.Render(t, ".", "permissions", in)
			assertMapsEqual(t, "routes second render", routesFiles, routesFiles2)
			assertMapsEqual(t, "labels second render", labelsFiles, labelsFiles2)
			assertMapsEqual(t, "permissions second render", permFiles, permFiles2)

			if len(routesFiles) != 1 {
				t.Fatalf("expected 1 routes file, got %v", mapKeys(routesFiles))
			}

			if len(labelsFiles) != 1 {
				t.Fatalf("expected 1 labels file, got %v", mapKeys(labelsFiles))
			}

			switch name {
			case "empty", "strings_only":
				if len(permFiles) != 0 {
					t.Fatalf("expected no permissions file, got %v", mapKeys(permFiles))
				}
			default:
				if len(permFiles) != 1 {
					t.Fatalf("expected 1 permissions file, got %v", mapKeys(permFiles))
				}
			}

			// Every labels output must pass i18n's labels generator without error.
			tmpDir := t.TempDir()
			var i18nInputs []genxtest.Input
			for rel, content := range labelsFiles {
				dst := filepath.Join(tmpDir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(dst, content, 0o644); err != nil {
					t.Fatal(err)
				}
				i18nInputs = append(i18nInputs, genxtest.Input{Path: dst})
			}
			_ = genxtest.Render(t, i18nDir, "labels", i18nInputs...)

			got := make(map[string][]byte, len(routesFiles)+len(labelsFiles)+len(permFiles))
			for k, v := range routesFiles {
				got[k] = v
			}
			for k, v := range labelsFiles {
				got[k] = v
			}
			for k, v := range permFiles {
				got[k] = v
			}

			goldenDir := filepath.Join("testdata", "generators", name)
			if *updateGoldens {
				if err := os.RemoveAll(goldenDir); err != nil {
					t.Fatal(err)
				}
				for k, v := range got {
					p := filepath.Join(goldenDir, filepath.FromSlash(k))
					if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(p, v, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				return
			}

			want := readGoldenDir(t, goldenDir)
			assertMapsEqual(t, "golden", want, got)
		})
	}
}

func readGoldenDir(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := make(map[string][]byte)
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertMapsEqual(t *testing.T, label string, want, got map[string][]byte) {
	t.Helper()
	wantKeys := mapKeys(want)
	gotKeys := mapKeys(got)
	if !slices.Equal(wantKeys, gotKeys) {
		t.Fatalf("%s keys mismatch:\nwant: %v\ngot:  %v", label, wantKeys, gotKeys)
	}
	for _, k := range wantKeys {
		if !bytes.Equal(want[k], got[k]) {
			t.Fatalf("%s mismatch for %s:\ngot:\n%s\nwant:\n%s", label, k, got[k], want[k])
		}
	}
}

func mapKeys(m map[string][]byte) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

type fatalRecorder struct {
	testing.TB
	msg string
}

func (r *fatalRecorder) Helper() {}

func (r *fatalRecorder) Fatalf(format string, args ...any) {
	r.msg = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func (r *fatalRecorder) Fatal(args ...any) {
	r.msg = fmt.Sprint(args...)
	runtime.Goexit()
}

func renderFails(t *testing.T, fn func(testing.TB)) string {
	t.Helper()
	rec := &fatalRecorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(rec)
	}()
	<-done
	return rec.msg
}

func TestPermissionsTwoFilesError(t *testing.T) {
	tmpDir := t.TempDir()
	doc := func(dir, pkg string) string {
		return fmt.Sprintf(`{
  "domain": "routes/v1",
  "producer": "handlers",
  "source": %q,
  "package": {"name": %q, "dir": %q},
  "surface": "html",
  "prefix": "/%s",
  "routes": [
    {
      "key": "orders.manage",
      "method": "GET",
      "pattern": "/",
      "name": "Orders",
      "var": "L10nOrders",
      "text": "Manage orders",
      "auth": "permission",
      "permission": "orders.manage",
      "view": false,
      "search": false,
      "params": []
    }
  ],
  "permissions": [
    {
      "key": "orders.manage",
      "var": "PermOrdersManage",
      "text": "Manage orders",
      "level": "verified"
    }
  ]
}
`, dir, pkg, dir, pkg)
	}

	aPath := filepath.Join(tmpDir, "a", "zz_aroutes.routes.json")
	bPath := filepath.Join(tmpDir, "b", "zz_broutes.routes.json")
	for _, f := range []struct {
		path string
		body string
	}{
		{aPath, doc("internal/a", "aroutes")},
		{bPath, doc("internal/b", "broutes")},
	} {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f.path, []byte(f.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Pass bPath before aPath to confirm output reports dirs in path order.
	got := renderFails(t, func(tb testing.TB) {
		genxtest.Render(tb, ".", "permissions",
			genxtest.Input{Path: bPath},
			genxtest.Input{Path: aPath})
	})
	want := `permission "orders.manage" is in internal/a and internal/b; declare it in one and import it from there by its variable`
	if !strings.Contains(got, want) {
		t.Fatalf("error = %q, want substring %q", got, want)
	}
}

// A15: a routes package whose routes all import their permissions declares
// none, so it gets no permissions file.
func TestPermissionsAllImported(t *testing.T) {
	tmp := t.TempDir()
	write := func(dir, pkg string, route map[string]any, perms []any) string {
		doc := map[string]any{
			"domain": "routes/v1", "producer": "handlers", "source": dir,
			"package": map[string]any{"name": pkg, "dir": dir, "path": "toy/" + dir},
			"surface": "html", "prefix": "/" + pkg,
			"routes": []any{route}, "permissions": perms,
		}
		b, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(tmp, dir, "zz_"+pkg+".routes.json")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	route := func(key string) map[string]any {
		return map[string]any{
			"key": key, "method": "GET", "pattern": "/", "name": "R", "var": "L10nR", "text": "Route",
			"auth": "permission", "view": false, "search": false, "params": []any{},
		}
	}
	declRoute := route("api.list")
	declRoute["permission"] = "orders.read"
	pDecl := write("internal/api", "apiroutes", declRoute,
		[]any{map[string]any{"key": "orders.read", "var": "PermOrdersRead", "text": "Read orders", "level": "verified"}})
	impRoute := route("admin.list")
	impRoute["permissionGo"] = map[string]any{"import": "toy/internal/api", "alias": "apiroutes", "name": "PermOrdersRead"}
	pImp := write("internal/admin", "adminroutes", impRoute, []any{})

	files := genxtest.Render(t, ".", "permissions",
		genxtest.Input{Path: pDecl},
		genxtest.Input{Path: pImp})
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %v", mapKeys(files))
	}
	if _, ok := files["internal/api/zz_apiroutes_permissions.go"]; !ok {
		t.Fatalf("expected internal/api/zz_apiroutes_permissions.go, got %v", mapKeys(files))
	}
}

func TestPermissionsUnknownLevelError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "zz_bad.routes.json")
	body := `{
  "domain": "routes/v1",
  "producer": "handlers",
  "source": "internal/bad",
  "package": {"name": "badroutes", "dir": "internal/bad"},
  "surface": "html",
  "prefix": "/bad",
  "routes": [],
  "permissions": [
    {"key": "x.y", "var": "PermXY", "text": "XY", "level": "admin"}
  ]
}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := renderFails(t, func(tb testing.TB) {
		genxtest.Render(tb, ".", "permissions", genxtest.Input{Path: p})
	})
	if !strings.Contains(got, "permissions: unknown level admin") {
		t.Fatalf("error = %q, want unknown level", got)
	}
}

// A15: a route table carries the permission itself. A permission the
// package declares is its own variable; one a route imports is the variable
// of the package it imports it from, business code or another routes
// package, which the routes package imports by its path.
func TestRoutesA15PermissionValues(t *testing.T) {
	type perm struct {
		key string
	}
	type route struct {
		key, perm string
		goRef     map[string]any
	}
	write := func(t *testing.T, tmp, dir, pkg, path string, routes []route, perms []perm) string {
		t.Helper()
		var rs, ps []any
		for i, r := range routes {
			m := map[string]any{
				"key": r.key, "method": "GET", "pattern": fmt.Sprintf("/r%d", i),
				"name": fmt.Sprintf("R%d", i), "var": fmt.Sprintf("L10nR%d", i), "text": "Route",
				"auth": "permission", "view": false, "search": false, "params": []any{},
			}
			if r.goRef != nil {
				m["permissionGo"] = r.goRef
			} else {
				m["permission"] = r.perm
			}
			rs = append(rs, m)
		}
		for _, p := range perms {
			v := "Perm"
			for _, w := range strings.Split(p.key, ".") {
				v += strings.ToUpper(w[:1]) + w[1:]
			}
			m := map[string]any{"key": p.key, "var": v, "text": "Permission text", "level": "verified"}
			ps = append(ps, m)
		}
		pkgDoc := map[string]any{"name": pkg, "dir": dir}
		if path != "" {
			pkgDoc["path"] = path
		}
		doc := map[string]any{
			"domain": "routes/v1", "producer": "handlers", "source": dir,
			"package": pkgDoc, "surface": "html", "prefix": "/" + pkg,
			"routes": rs, "permissions": ps,
		}
		if ps == nil {
			doc["permissions"] = []any{}
		}
		b, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(tmp, dir, "zz_"+pkg+".routes.json")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	apiRead := map[string]any{"import": "toy/internal/api", "alias": "apiroutes", "name": "PermOrdersRead"}

	t.Run("declared_and_imported", func(t *testing.T) {
		tmp := t.TempDir()
		api := write(t, tmp, "internal/api", "apiroutes", "toy/internal/api",
			[]route{{key: "orders.read", perm: "orders.read"}},
			[]perm{{key: "orders.read"}})
		admin := write(t, tmp, "internal/admin", "adminroutes", "toy/internal/admin",
			[]route{
				{key: "orders.list", goRef: apiRead},
				{key: "payments.refund", goRef: map[string]any{"import": "toy/payment", "alias": "payment", "name": "PermRefund"}},
			},
			nil)
		files := genxtest.Render(t, ".", "routes", genxtest.Input{Path: api}, genxtest.Input{Path: admin})
		apiGo := string(files["internal/api/zz_apiroutes_routes.go"])
		adminGo := string(files["internal/admin/zz_adminroutes_routes.go"])
		if want := "Permission: PermOrdersRead,"; !strings.Contains(apiGo, want) {
			t.Errorf("apiroutes lacks %q:\n%s", want, apiGo)
		}
		for _, want := range []string{
			`apiroutes "toy/internal/api"`,
			`payment "toy/payment"`,
			"Permission: apiroutes.PermOrdersRead,",
			"Permission: payment.PermRefund,",
		} {
			if !strings.Contains(adminGo, want) {
				t.Errorf("adminroutes lacks %q:\n%s", want, adminGo)
			}
		}
	})

	t.Run("imported_from_a_routes_package_that_lacks_it", func(t *testing.T) {
		tmp := t.TempDir()
		api := write(t, tmp, "internal/api", "apiroutes", "toy/internal/api",
			[]route{{key: "orders.export", perm: "orders.export"}},
			[]perm{{key: "orders.export"}})
		admin := write(t, tmp, "internal/admin", "adminroutes", "toy/internal/admin",
			[]route{{key: "orders.list", goRef: apiRead}}, nil)
		got := renderFails(t, func(tb testing.TB) {
			genxtest.Render(tb, ".", "routes", genxtest.Input{Path: api}, genxtest.Input{Path: admin})
		})
		want := "routes: internal/admin: orders.list imports PermOrdersRead from internal/api, which declares no such permission"
		if !strings.Contains(got, want) {
			t.Fatalf("error = %q, want substring %q", got, want)
		}
	})

	t.Run("imported_from_its_own_routes_package", func(t *testing.T) {
		tmp := t.TempDir()
		api := write(t, tmp, "internal/api", "apiroutes", "toy/internal/api",
			[]route{{key: "orders.read", perm: "orders.read"}, {key: "orders.list", goRef: apiRead}},
			[]perm{{key: "orders.read"}})
		got := renderFails(t, func(tb testing.TB) {
			genxtest.Render(tb, ".", "routes", genxtest.Input{Path: api})
		})
		want := "routes: internal/api: orders.list imports PermOrdersRead from its own routes package: name the permission by its key"
		if !strings.Contains(got, want) {
			t.Fatalf("error = %q, want substring %q", got, want)
		}
	})

	t.Run("imports_in_a_circle", func(t *testing.T) {
		tmp := t.TempDir()
		a := write(t, tmp, "internal/a", "aroutes", "toy/internal/a",
			[]route{{key: "a.one", perm: "a.one"}, {key: "a.two", goRef: map[string]any{"import": "toy/internal/b", "alias": "broutes", "name": "PermBOne"}}},
			[]perm{{key: "a.one"}})
		b := write(t, tmp, "internal/b", "broutes", "toy/internal/b",
			[]route{{key: "b.one", perm: "b.one"}, {key: "b.two", goRef: map[string]any{"import": "toy/internal/a", "alias": "aroutes", "name": "PermAOne"}}},
			[]perm{{key: "b.one"}})
		got := renderFails(t, func(tb testing.TB) {
			genxtest.Render(tb, ".", "routes", genxtest.Input{Path: a}, genxtest.Input{Path: b})
		})
		want := "routes: internal/a imports a permission from a routes package that imports one back from it: declare the permissions they share in one of them, or in business code"
		if !strings.Contains(got, want) {
			t.Fatalf("error = %q, want substring %q", got, want)
		}
	})
}
