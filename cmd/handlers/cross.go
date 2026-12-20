package main

import (
	"encoding/json"
	"fmt"
	"go/token"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/epistemer/handlers/cmd/internal/directive"
)

type vettedPkg struct {
	dir           string
	relDir        string
	pkg           *directive.Package
	prefix        string
	pkgDir        string
	pkgName       string
	routesFile    string
	routesFileAbs string
}

type routesFileEntry struct {
	absPath string
	relPath string
	doc     routesDoc
}

type crossRoute struct {
	sourceID       int
	key            string
	displayPattern string
	muxPattern     string
	pos            token.Position
	refFile        string
	refLine        int
}

type crossPerm struct {
	sourceID int
	key      string
	pkgDir   string
	pos      token.Position
}

func crossVet(modRoot string, vetted []vettedPkg, baselineRef string) ([]directive.Diagnostic, error) {
	var files []routesFileEntry
	err := filepath.WalkDir(modRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != modRoot && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, "zz_") && strings.HasSuffix(name, ".routes.json") {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var doc routesDoc
			if err := json.Unmarshal(b, &doc); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			rel, err := relSlash(modRoot, path)
			if err != nil {
				return err
			}
			files = append(files, routesFileEntry{
				absPath: path,
				relPath: rel,
				doc:     doc,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].relPath < files[j].relPath
	})

	replaced := make([]bool, len(files))
	for vi := range vetted {
		vp := &vetted[vi]
		vp.pkgDir = vp.relDir
		for fi, f := range files {
			if f.doc.Source == vp.relDir {
				replaced[fi] = true
				vp.prefix = f.doc.Prefix
				if f.doc.Package.Dir != "" {
					vp.pkgDir = f.doc.Package.Dir
				}
				if f.doc.Package.Name != "" {
					vp.pkgName = f.doc.Package.Name
				}
				vp.routesFile = f.relPath
				vp.routesFileAbs = f.absPath
				break
			}
		}
		if vp.pkgName == "" {
			if vp.pkg != nil && vp.pkg.Name != "" {
				vp.pkgName = vp.pkg.Name + "routes"
			} else {
				vp.pkgName = filepath.Base(vp.pkgDir)
			}
		}
	}

	var diags []directive.Diagnostic

	if baselineRef != "" {
		for _, vp := range vetted {
			if vp.routesFileAbs == "" {
				continue
			}
			if baseBytes, ok := loadGitFile(baselineRef, vp.routesFileAbs); ok {
				newDoc := buildRoutesDoc(vp.pkg, vp.relDir, vp.pkgName, vp.pkgDir, vp.prefix)
				diags = append(diags, compareBaseline(baseBytes, baselineRef, vp.routesFile, newDoc)...)
			}
		}
	}

	// A15: a route imports a permission by its Go variable. When the
	// variable is another routes package's, that package must declare it.
	type crossPackage struct {
		dir  string
		path string          // import path; "" when unknown
		vars map[string]bool // declared permission variables
	}
	type crossImport struct {
		name, from string // as the route wrote them: Name from <package>
		importPath string
		takingDir  string
		pos        token.Position
	}

	var allRoutes []crossRoute
	var allPerms []crossPerm
	var allPackages []crossPackage
	var allImports []crossImport
	sourceID := 0

	for fi, f := range files {
		if replaced[fi] {
			continue
		}
		sourceID++
		pos := token.Position{Filename: f.relPath, Line: 1, Column: 1}
		pkgDir := f.doc.Package.Dir
		if pkgDir == "" {
			pkgDir = filepath.ToSlash(filepath.Dir(f.relPath))
		}
		vars := make(map[string]bool)
		for _, r := range f.doc.Routes {
			allRoutes = append(allRoutes, crossRoute{
				sourceID:       sourceID,
				key:            r.Key,
				displayPattern: r.Method + " " + f.doc.Prefix + r.Pattern,
				muxPattern:     r.Method + " " + f.doc.Prefix + muxPath(r.Pattern),
				pos:            pos,
				refFile:        f.relPath,
				refLine:        1,
			})
			if r.PermissionGo != nil {
				allImports = append(allImports, crossImport{
					name:       r.PermissionGo.Name,
					from:       r.PermissionGo.Alias,
					importPath: r.PermissionGo.Import,
					takingDir:  pkgDir,
					pos:        pos,
				})
			}
		}
		for _, p := range f.doc.Permissions {
			vars[p.Var] = true
			allPerms = append(allPerms, crossPerm{
				sourceID: sourceID,
				key:      p.Key,
				pkgDir:   pkgDir,
				pos:      pos,
			})
		}
		allPackages = append(allPackages, crossPackage{dir: pkgDir, path: f.doc.Package.Path, vars: vars})
	}

	for _, vp := range vetted {
		sourceID++
		if vp.pkg == nil || (vp.routesFile == "" && len(vp.pkg.Routes) == 0) {
			continue
		}
		vars := make(map[string]bool)
		seenPermInPkg := make(map[string]bool)
		for _, r := range vp.pkg.Routes {
			if r.Key != "" {
				refFile := r.Pos.Filename
				if rel, err := relSlash(modRoot, r.Pos.Filename); err == nil {
					refFile = rel
				}
				allRoutes = append(allRoutes, crossRoute{
					sourceID:       sourceID,
					key:            r.Key,
					displayPattern: strings.ToUpper(r.Method) + " " + vp.prefix + r.Path,
					muxPattern:     strings.ToUpper(r.Method) + " " + vp.prefix + muxPath(r.Path),
					pos:            r.Pos,
					refFile:        refFile,
					refLine:        r.Pos.Line,
				})
			}
			if r.Auth != "" && r.Auth != "unverified" {
				continue
			}
			if r.PermName != "" {
				if r.PermImport != "" {
					pos := r.PermPos
					if pos.Filename == "" {
						pos = r.Pos
					}
					allImports = append(allImports, crossImport{
						name:       r.PermName,
						from:       r.PermFrom,
						importPath: r.PermImport,
						takingDir:  vp.pkgDir,
						pos:        pos,
					})
				}
				continue
			}
			pk := r.Perm
			if pk == "" {
				pk = r.Key
			}
			if pk != "" && !seenPermInPkg[pk] {
				seenPermInPkg[pk] = true
				vars[permGoName(pk)] = true
				allPerms = append(allPerms, crossPerm{
					sourceID: sourceID,
					key:      pk,
					pkgDir:   vp.pkgDir,
					pos:      r.Pos,
				})
			}
		}
		allPackages = append(allPackages, crossPackage{
			dir:  vp.pkgDir,
			path: directive.ImportPath(filepath.Join(modRoot, filepath.FromSlash(vp.pkgDir))),
			vars: vars,
		})
	}

	seenKeys := make(map[string]crossRoute)
	for _, r := range allRoutes {
		if first, ok := seenKeys[r.key]; ok {
			if first.sourceID != r.sourceID {
				diags = append(diags, directive.Diagnostic{
					Pos:      r.pos,
					Severity: directive.Error,
					Message:  fmt.Sprintf("key %q also at %s:%d", r.key, first.refFile, first.refLine),
				})
			}
		} else {
			seenKeys[r.key] = r
		}
	}

	seenPerms := make(map[string]crossPerm)
	for _, p := range allPerms {
		if first, ok := seenPerms[p.key]; ok {
			if first.sourceID != p.sourceID {
				diags = append(diags, directive.Diagnostic{
					Pos:      p.pos,
					Severity: directive.Error,
					Message:  fmt.Sprintf("permission %q is in %s and %s; declare it in one and import it from there with \"h:perm %s from <package>\"", p.key, first.pkgDir, p.pkgDir, permGoName(p.key)),
				})
			}
		} else {
			seenPerms[p.key] = p
		}
	}

	for _, im := range allImports {
		for _, cp := range allPackages {
			if cp.path == "" || cp.path != im.importPath {
				continue
			}
			if !cp.vars[im.name] {
				diags = append(diags, directive.Diagnostic{
					Pos:      im.pos,
					Severity: directive.Error,
					Message:  fmt.Sprintf("h:perm %s from %s in %s: %s declares no permission %s", im.name, im.from, im.takingDir, cp.dir, im.name),
				})
			}
			break
		}
	}

	seenPatterns := make(map[string]crossRoute)
	mux := http.NewServeMux()
	var registered []crossRoute
	for _, r := range allRoutes {
		if first, ok := seenPatterns[r.displayPattern]; ok {
			if first.sourceID != r.sourceID {
				diags = append(diags, directive.Diagnostic{
					Pos:      r.pos,
					Severity: directive.Error,
					Message:  fmt.Sprintf("%s also at %s:%d", r.displayPattern, first.refFile, first.refLine),
				})
			}
			continue
		}
		seenPatterns[r.displayPattern] = r

		if !tryServeMux(mux, r.muxPattern) {
			for _, prev := range registered {
				if prev.sourceID == r.sourceID {
					continue
				}
				if muxConflicts(prev.muxPattern, r.muxPattern) {
					diags = append(diags, directive.Diagnostic{
						Pos:      r.pos,
						Severity: directive.Error,
						Message:  fmt.Sprintf("%s conflicts with %s at %s:%d", r.displayPattern, prev.displayPattern, prev.refFile, prev.refLine),
					})
					break
				}
			}
			continue
		}
		registered = append(registered, r)
	}

	return diags, nil
}

func muxPath(p string) string {
	if p == "/" {
		return "/{$}"
	}
	return p
}

func tryServeMux(mux *http.ServeMux, pattern string) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	mux.HandleFunc(pattern, func(http.ResponseWriter, *http.Request) {})
	return true
}

func muxConflicts(a, b string) bool {
	m := http.NewServeMux()
	if !tryServeMux(m, a) {
		return false
	}
	return !tryServeMux(m, b)
}

// countCommittedTakingRoutes counts, per permission variable, the routes of
// the module's other committed routes files that import it from the routes
// package at importPath (A15).
func countCommittedTakingRoutes(modRoot, skipSource, skipOutRel, importPath string) map[string]int {
	counts := make(map[string]int)
	if modRoot == "" || importPath == "" {
		return counts
	}
	_ = filepath.WalkDir(modRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != modRoot && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, "zz_") && strings.HasSuffix(name, ".routes.json") {
			b, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			var doc routesDoc
			if err := json.Unmarshal(b, &doc); err != nil {
				return nil
			}
			if doc.Source == skipSource || (skipOutRel != "" && doc.Package.Dir == skipOutRel) {
				return nil
			}
			for _, r := range doc.Routes {
				if r.PermissionGo != nil && r.PermissionGo.Import == importPath {
					counts[r.PermissionGo.Name]++
				}
			}
		}
		return nil
	})
	return counts
}

// committedRoutesFor returns the package name and directory of the committed
// routes file whose source is sourceRel, or "" when there is none.
func committedRoutesFor(modRoot, sourceRel string) (pkgName, outRel string) {
	_ = filepath.WalkDir(modRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || pkgName != "" {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != modRoot && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasPrefix(name, "zz_") || !strings.HasSuffix(name, ".routes.json") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var doc routesDoc
		if json.Unmarshal(b, &doc) == nil && doc.Source == sourceRel {
			pkgName, outRel = doc.Package.Name, doc.Package.Dir
		}
		return nil
	})
	return pkgName, outRel
}
