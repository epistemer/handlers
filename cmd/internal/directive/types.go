package directive

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

var (
	textMarshalerIface   = buildTextMarshaler()
	textUnmarshalerIface = buildTextUnmarshaler()
)

func buildTextMarshaler() *types.Interface {
	byteSlice := types.NewSlice(types.Typ[types.Byte])
	errType := types.Universe.Lookup("error").Type()
	sig := types.NewSignatureType(nil, nil, nil, nil,
		types.NewTuple(
			types.NewVar(token.NoPos, nil, "", byteSlice),
			types.NewVar(token.NoPos, nil, "", errType),
		), false)
	return types.NewInterfaceType([]*types.Func{
		types.NewFunc(token.NoPos, nil, "MarshalText", sig),
	}, nil).Complete()
}

func buildTextUnmarshaler() *types.Interface {
	byteSlice := types.NewSlice(types.Typ[types.Byte])
	errType := types.Universe.Lookup("error").Type()
	sig := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "", byteSlice)),
		types.NewTuple(types.NewVar(token.NoPos, nil, "", errType)),
		false)
	return types.NewInterfaceType([]*types.Func{
		types.NewFunc(token.NoPos, nil, "UnmarshalText", sig),
	}, nil).Complete()
}

// Types type-checks the package in dir with go/packages and checks parameter types (§4.2).
// It returns only the diagnostics that need type information. Cancelling ctx
// stops the go command it runs.
func Types(ctx context.Context, dir string, pkg *Package, out string, opts ...TypesOption) ([]Diagnostic, error) {
	if pkg == nil || len(pkg.Routes) == 0 {
		return nil, nil
	}
	var o typesOptions
	for _, opt := range opts {
		opt(&o)
	}

	cfg := &packages.Config{
		Context: ctx,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles |
			packages.NeedImports | packages.NeedTypes | packages.NeedTypesInfo |
			packages.NeedSyntax | packages.NeedModule,
		Dir: dir,
	}
	lpkgs, err := packages.Load(cfg, ".")
	if err != nil {
		return nil, err
	}
	if len(lpkgs) == 0 {
		return nil, fmt.Errorf("no package found in %s", dir)
	}
	lpkg := lpkgs[0]

	if len(lpkg.Errors) > 0 && o.notYet {
		// A12 (F37): gen writes the route table, and the builders the package
		// links to are written after it (by the routes generator), so an
		// undefined name of the routes package isn't an error yet. Any other
		// error still is; vet, which runs after generation, is the check that
		// the links resolve.
		if _, rest := splitRouteErrors(lpkg, dir, out); len(rest) < len(lpkg.Errors) {
			lpkg.Errors = rest
		}
	}

	if len(lpkg.Errors) > 0 {
		if diag, ok := findRouteDiagnostic(lpkg, dir, out); ok {
			return []Diagnostic{diag}, nil
		}
		pos, msg := formatPackageError(lpkg.Errors[0], dir)
		return []Diagnostic{{
			Pos:      pos,
			Severity: Error,
			Message:  "the package doesn't type-check: " + msg,
		}}, nil
	}

	if lpkg.Types == nil || pkg.Type == "" {
		return nil, nil
	}
	recvObj := lpkg.Types.Scope().Lookup(pkg.Type)
	if recvObj == nil {
		return nil, nil
	}
	recvPtr := types.NewPointer(recvObj.Type())

	var diags []Diagnostic
	for ri := range pkg.Routes {
		r := &pkg.Routes[ri]
		if len(r.Params) == 0 {
			continue
		}
		fnObj, _, _ := types.LookupFieldOrMethod(recvPtr, true, lpkg.Types, r.Handler)
		fn, ok := fnObj.(*types.Func)
		if !ok {
			continue
		}
		sig, ok := fn.Type().(*types.Signature)
		if !ok || sig.Params().Len() < 2+len(r.Params) {
			continue
		}

		restName := ""
		for _, wc := range extractWildcards(r.Path) {
			if wc.isRest {
				restName = wc.name
			}
		}

		sigParams := sig.Params()
		for i := range r.Params {
			p := &r.Params[i]
			pt := sigParams.At(2 + i).Type()
			typeName := types.TypeString(pt, types.RelativeTo(lpkg.Types))

			if b, ok := pt.(*types.Basic); ok && b.Kind() == types.Invalid {
				diags = append(diags, Diagnostic{
					Pos:      p.Pos,
					Severity: Error,
					Message:  fmt.Sprintf("parameter %s: its type can't be resolved", p.Name),
				})
				continue
			}

			if isDeclaredInPackage(pt, lpkg.Types) {
				diags = append(diags, Diagnostic{
					Pos:      p.Pos,
					Severity: Error,
					Message:  fmt.Sprintf("parameter %s: type %s is declared in this package; declare it in another so the generated package can import it", p.Name, typeName),
				})
				continue
			}

			if restName != "" && p.Name == restName {
				if !isStringType(pt) {
					diags = append(diags, Diagnostic{
						Pos:      p.Pos,
						Severity: Error,
						Message:  fmt.Sprintf("parameter %s: a {%s...} wildcard needs a string type", p.Name, restName),
					})
					continue
				}
				recordParamType(p, pt, lpkg.Types)
				continue
			}

			if !isSupportedBasic(pt) && !implementsTextCodec(pt) {
				diags = append(diags, Diagnostic{
					Pos:      p.Pos,
					Severity: Error,
					Message:  fmt.Sprintf("parameter %s: type %s can't be read from a path", p.Name, typeName),
				})
				continue
			}

			recordParamType(p, pt, lpkg.Types)
		}
	}

	diags = append(diags, resolvePermImport(lpkg, dir, pkg, out, recvPtr)...)

	sortDiagnostics(diags)
	return diags, nil
}

// accessPath is the package whose *Perm a route's permission is (A15).
const accessPath = "github.com/epistemer/auth/access"

// ImportPath returns the import path of the package in dir, from the
// go.mod above it; "" when dir is outside a module (A15).
func ImportPath(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	modDir, modPath := findModuleInfo(dir)
	return computeOutImportPath(filepath.Clean(dir), modDir, modPath)
}

// resolvePermImport resolves "h:perm <Name> from <package>" (A15) through
// the imports of the file that declares the handler: <package> is a package
// that file imports, other than this package's own routes package, and
// <Name> a permission it declares. It records the import path and package
// name on the route.
func resolvePermImport(lpkg *packages.Package, dir string, pkg *Package, out string, recvPtr types.Type) []Diagnostic {
	if out != "" && !filepath.IsAbs(out) {
		if abs, err := filepath.Abs(out); err == nil {
			out = abs
		}
	}
	modDir, modPath := findModuleInfo(dir)
	if lpkg.Module != nil {
		if lpkg.Module.Dir != "" {
			modDir = lpkg.Module.Dir
		}
		if lpkg.Module.Path != "" {
			modPath = lpkg.Module.Path
		}
	}
	outImportPath := computeOutImportPath(filepath.Clean(out), modDir, modPath)

	imported := make(map[string]*types.Package)
	for _, ip := range lpkg.Types.Imports() {
		imported[ip.Path()] = ip
	}

	var diags []Diagnostic
	for ri := range pkg.Routes {
		r := &pkg.Routes[ri]
		if r.PermName == "" {
			continue
		}
		pos := r.PermPos
		if pos.Filename == "" {
			pos = r.Pos
		}
		fail := func(format string, args ...any) {
			diags = append(diags, Diagnostic{Pos: pos, Severity: Error, Message: fmt.Sprintf("h:perm %s from %s: ", r.PermName, r.PermFrom) + fmt.Sprintf(format, args...)})
		}

		file := r.Pos.Filename
		if fnObj, _, _ := types.LookupFieldOrMethod(recvPtr, true, lpkg.Types, r.Handler); fnObj != nil {
			if f := lpkg.Fset.Position(fnObj.Pos()).Filename; f != "" {
				file = f
			}
		}
		if file != "" && !filepath.IsAbs(file) {
			file = filepath.Join(dir, file)
		}
		var impPath string
		for _, spec := range findFileImports(lpkg, dir, file) {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			// A blank import names the package by its own name: a file
			// whose only use of a package is a permission imports it so.
			local := ""
			if spec.Name != nil && spec.Name.Name != "_" {
				local = spec.Name.Name
			} else if ip, ok := imported[p]; ok {
				local = ip.Name()
			} else {
				local = path.Base(p)
			}
			if local == r.PermFrom {
				impPath = p
				break
			}
		}
		if impPath == "" {
			fail("%s isn't imported by %s", r.PermFrom, filepath.Base(file))
			continue
		}
		if outImportPath != "" && impPath == outImportPath {
			fail("%s is this package's routes package: write the permission's key", r.PermFrom)
			continue
		}
		pkgName, msg := lookupPermImport(imported[impPath], impPath, r.PermName, modDir, modPath)
		if msg != "" {
			fail("%s", msg)
			continue
		}
		r.PermImport = impPath
		r.PermPkgName = pkgName
	}
	return diags
}

// ResolvePermImportPath checks x-permission's "<Name> from <import path>"
// (A15), loading the package from dir. It returns the package's name, or a
// message saying what is wrong.
func ResolvePermImportPath(dir, importPath, name string) (pkgName, msg string) {
	modDir, modPath := findModuleInfo(dir)
	var tp *types.Package
	cfg := &packages.Config{
		Context: context.Background(),
		Dir:     dir,
		Mode:    packages.NeedName | packages.NeedTypes,
	}
	if pkgs, err := packages.Load(cfg, importPath); err == nil && len(pkgs) == 1 && pkgs[0].Types != nil && len(pkgs[0].Errors) == 0 {
		tp = pkgs[0].Types
	}
	return lookupPermImport(tp, importPath, name, modDir, modPath)
}

// lookupPermImport checks that the package at importPath declares name as a
// permission: an exported variable of type *access.Perm in tp, its type
// information when it loaded, or a permission the routes file in its
// directory declares (a routes package whose Go is not generated yet). It
// returns the package's name, or a message saying what is wrong.
func lookupPermImport(tp *types.Package, importPath, name, modDir, modPath string) (pkgName, msg string) {
	if tp != nil {
		if obj := tp.Scope().Lookup(name); obj != nil && obj.Exported() {
			v, ok := obj.(*types.Var)
			if ok && v.Type() == types.Typ[types.Invalid] {
				return "", fmt.Sprintf("%s can't be loaded", importPath)
			}
			if !ok || !isAccessPerm(v.Type()) {
				return "", fmt.Sprintf("%s.%s is %s, not a variable of type *access.Perm", tp.Name(), name, types.ObjectString(obj, types.RelativeTo(tp)))
			}
			return tp.Name(), ""
		}
	}
	if doc, ok := routesDocFor(importPath, modDir, modPath); ok {
		for _, p := range doc.Permissions {
			if p.Var == name {
				return doc.Package.Name, ""
			}
		}
		return "", fmt.Sprintf("%s declares no permission %s", importPath, name)
	}
	if tp == nil {
		return "", fmt.Sprintf("%s can't be loaded", importPath)
	}
	return "", fmt.Sprintf("%s declares no %s", importPath, name)
}

// routesFileDoc is the part of a routes/v1 file lookupPermImport reads.
type routesFileDoc struct {
	Package struct {
		Name string `json:"name"`
		Path string `json:"path"`
	} `json:"package"`
	Permissions []struct {
		Key string `json:"key"`
		Var string `json:"var"`
	} `json:"permissions"`
}

// routesDocFor reads the routes file of the routes package at importPath,
// when importPath is in the module at modDir.
func routesDocFor(importPath, modDir, modPath string) (routesFileDoc, bool) {
	if modDir == "" || modPath == "" {
		return routesFileDoc{}, false
	}
	var pkgDir string
	switch {
	case importPath == modPath:
		pkgDir = modDir
	case strings.HasPrefix(importPath, modPath+"/"):
		pkgDir = filepath.Join(modDir, filepath.FromSlash(strings.TrimPrefix(importPath, modPath+"/")))
	default:
		return routesFileDoc{}, false
	}
	matches, _ := filepath.Glob(filepath.Join(pkgDir, "zz_*.routes.json"))
	for _, m := range matches {
		b, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		var doc routesFileDoc
		if json.Unmarshal(b, &doc) != nil {
			continue
		}
		if doc.Package.Path == "" || doc.Package.Path == importPath {
			return doc, true
		}
	}
	return routesFileDoc{}, false
}

// isAccessPerm reports whether t is *access.Perm.
func isAccessPerm(t types.Type) bool {
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == accessPath && named.Obj().Name() == "Perm"
}

func recordParamType(p *Param, pt types.Type, pkg *types.Package) {
	u := types.Unalias(pt)
	switch t := u.(type) {
	case *types.Named:
		if obj := t.Obj(); obj != nil && obj.Pkg() != nil {
			p.ImportPath = obj.Pkg().Path()
			p.PkgName = obj.Pkg().Name()
			p.TypeName = p.PkgName + "." + obj.Name()
		} else {
			p.TypeName = types.TypeString(pt, types.RelativeTo(pkg))
		}
	case *types.Basic:
		p.ImportPath = ""
		p.PkgName = ""
		p.TypeName = t.Name()
	default:
		p.TypeName = types.TypeString(pt, types.RelativeTo(pkg))
	}

	if implementsTextCodec(pt) {
		p.Parse = "text"
		return
	}
	if b, ok := pt.Underlying().(*types.Basic); ok {
		p.Parse = basicParseName(b.Kind())
	}
}

func basicParseName(k types.BasicKind) string {
	switch k {
	case types.String:
		return "string"
	case types.Bool:
		return "bool"
	case types.Int:
		return "int"
	case types.Int8:
		return "int8"
	case types.Int16:
		return "int16"
	case types.Int32:
		return "int32"
	case types.Int64:
		return "int64"
	case types.Uint:
		return "uint"
	case types.Uint8:
		return "uint8"
	case types.Uint16:
		return "uint16"
	case types.Uint32:
		return "uint32"
	case types.Uint64:
		return "uint64"
	default:
		return ""
	}
}

func isDeclaredInPackage(t types.Type, pkg *types.Package) bool {
	if pkg == nil {
		return false
	}
	for {
		t = types.Unalias(t)
		switch u := t.(type) {
		case *types.Pointer:
			t = u.Elem()
		case *types.Slice:
			t = u.Elem()
		case *types.Array:
			t = u.Elem()
		case *types.Named:
			return u.Obj() != nil && u.Obj().Pkg() == pkg
		default:
			return false
		}
	}
}

func isStringType(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.String
}

func isSupportedBasic(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return false
	}
	switch b.Kind() {
	case types.String, types.Bool,
		types.Int, types.Int8, types.Int16, types.Int32, types.Int64,
		types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64:
		return true
	default:
		return false
	}
}

func implementsTextCodec(t types.Type) bool {
	if !types.Implements(t, textMarshalerIface) {
		return false
	}
	return types.Implements(t, textUnmarshalerIface) || types.Implements(types.NewPointer(t), textUnmarshalerIface)
}

func formatPackageError(e packages.Error, dir string) (token.Position, string) {
	if e.Pos != "" {
		return parsePackageErrorPos(e.Pos, dir), e.Msg
	}
	for line := range strings.SplitSeq(e.Msg, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.Index(line, ": "); idx > 0 {
			posPart := line[:idx]
			msgPart := line[idx+2:]
			pos := parsePackageErrorPos(posPart, dir)
			if pos.Filename != posPart {
				if !filepath.IsAbs(pos.Filename) {
					pos.Filename = filepath.Join(dir, filepath.Clean(pos.Filename))
				}
				return pos, msgPart
			}
		}
		return token.Position{Filename: dir, Line: 1, Column: 1}, line
	}
	return token.Position{Filename: dir, Line: 1, Column: 1}, e.Msg
}

func parsePackageErrorPos(posStr, fallbackDir string) token.Position {
	pos := token.Position{Filename: fallbackDir, Line: 1, Column: 1}
	if posStr == "" {
		return pos
	}
	// Format is typically "file:line:col" or "file:line" (and may have Windows drive letter like C:\...).
	parts := strings.Split(posStr, ":")
	if len(parts) >= 3 {
		if col, err := strconv.Atoi(parts[len(parts)-1]); err == nil {
			if line, err := strconv.Atoi(parts[len(parts)-2]); err == nil {
				pos.Filename = strings.Join(parts[:len(parts)-2], ":")
				pos.Line = line
				pos.Column = col
				return pos
			}
		}
	}
	if len(parts) >= 2 {
		if line, err := strconv.Atoi(parts[len(parts)-1]); err == nil {
			pos.Filename = strings.Join(parts[:len(parts)-1], ":")
			pos.Line = line
			return pos
		}
	}
	pos.Filename = posStr
	return pos
}

// TypesOption configures Types.
type TypesOption func(*typesOptions)

type typesOptions struct{ notYet bool }

// NotYet makes Types treat the errors A6 names, a name of the generated routes
// package or the import of that package before it exists, as not yet an
// error (F37, A12): the caller is gen, and the generated builders come after
// its table. Every other error is reported as before.
func NotYet() TypesOption { return func(o *typesOptions) { o.notYet = true } }

// splitRouteErrors splits lpkg's errors into those that go once the routes
// package is written again (a missing builder or package, which A6 reports, and
// what an older one doesn't fit), and the rest.
func splitRouteErrors(lpkg *packages.Package, dir, out string) (notYet, rest []packages.Error) {
	// go list reports each error twice, once with a position and once as
	// text with a position relative to dir; classify both against an
	// absolute dir.
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	for _, e := range lpkg.Errors {
		if routeOnly(lpkg, e, dir, out) {
			notYet = append(notYet, e)
		} else {
			rest = append(rest, e)
		}
	}
	return notYet, rest
}

// routeOnly reports whether e is entirely about such a thing. An error
// without a position is the compiler's text for several errors; it counts
// only when each of its lines does, so a real error bundled with a missing
// builder isn't passed over with it.
func routeOnly(lpkg *packages.Package, e packages.Error, dir, out string) bool {
	one := *lpkg
	if e.Pos != "" || !strings.Contains(strings.TrimSpace(e.Msg), "\n") {
		one.Errors = []packages.Error{e}
		_, ok := findRouteDiagnostic(&one, dir, out)
		return ok || olderRoutes(lpkg, e, dir, out)
	}
	lines := 0
	for line := range strings.SplitSeq(e.Msg, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasSuffix(line, "too many errors") {
			continue
		}
		if lines > 0 && (strings.HasPrefix(line, "have ") || strings.HasPrefix(line, "want ")) {
			continue // the rest of the error above
		}
		lines++
		one.Errors = []packages.Error{{Msg: line}}
		if _, ok := findRouteDiagnostic(&one, dir, out); !ok && !olderRoutes(lpkg, one.Errors[0], dir, out) {
			return false
		}
	}
	return lines > 0
}

// olderRoutes reports whether e only says that the routes package was written
// before the handlers became what they are: its Handler has a method that was
// renamed, removed or given other parameters, or a call of one of its builders
// has the arguments of the route as it is now. gen writes both again.
func olderRoutes(lpkg *packages.Package, e packages.Error, dir, out string) bool {
	pos, msg := formatPackageError(e, dir)
	msg, _, _ = strings.Cut(msg, "\n")

	if out != "" && !filepath.IsAbs(out) {
		if abs, err := filepath.Abs(out); err == nil {
			out = abs
		}
	}
	modDir, modPath := findModuleInfo(dir)
	if lpkg.Module != nil && lpkg.Module.Dir != "" && lpkg.Module.Path != "" {
		modDir, modPath = lpkg.Module.Dir, lpkg.Module.Path
	}
	outImportPath := computeOutImportPath(out, modDir, modPath)

	// The compiler names a type by its package's own name, whatever name the
	// file imports it by.
	if m := olderHandler.FindStringSubmatch(msg); m != nil {
		for _, spec := range findFileImports(lpkg, dir, absIn(dir, pos.Filename)) {
			impPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			if imp, ok := lpkg.Imports[impPath]; !ok || imp.Name != m[1] {
				continue
			}
			if impPath == outImportPath {
				return true
			}
		}
		return false
	}

	m := olderCall.FindStringSubmatch(msg)
	// What Register takes beside the handlers isn't generated.
	return m != nil && m[2] != "Register" && m[2] != "Mount" &&
		isGeneratedRoutesImport(lpkg, dir, pos.Filename, m[1], out, modDir, modPath, outImportPath)
}

var (
	olderHandler = regexp.MustCompile(`: \S+ does not implement (\w+)\.Handler \((?:missing method|wrong type for method) \w+\)$`)
	olderCall    = regexp.MustCompile(`^(?:(?:not enough|too many) arguments in call to|cannot use .+ in argument to) (\w+)\.(\w+)(?:: .+)?$`)
)

// absIn is file, or file in dir when it is relative.
func absIn(dir, file string) string {
	if !filepath.IsAbs(file) {
		file = filepath.Join(dir, file)
	}
	return filepath.Clean(file)
}

func findRouteDiagnostic(lpkg *packages.Package, dir, out string) (Diagnostic, bool) {
	if out != "" && !filepath.IsAbs(out) {
		if abs, err := filepath.Abs(out); err == nil {
			out = abs
		}
	}
	if out != "" {
		out = filepath.Clean(out)
	}

	modDir, modPath := findModuleInfo(dir)
	if lpkg.Module != nil {
		if lpkg.Module.Dir != "" {
			modDir = lpkg.Module.Dir
		}
		if lpkg.Module.Path != "" {
			modPath = lpkg.Module.Path
		}
	}
	outImportPath := computeOutImportPath(out, modDir, modPath)

	var qualifying []Diagnostic
	for _, e := range lpkg.Errors {
		pos, msg := formatPackageError(e, dir)

		if ident, name, ok := parseUndefinedPkgMember(msg); ok {
			if isGeneratedRoutesImport(lpkg, dir, pos.Filename, ident, out, modDir, modPath, outImportPath) {
				qualifying = append(qualifying, Diagnostic{
					Pos:      pos,
					Severity: Error,
					Message:  fmt.Sprintf("%s.%s doesn't exist yet: generate the route before linking to it", ident, name),
				})
				continue
			}
		}

		if outImportPath != "" && !hasGoFiles(out) && namesImport(e.Msg, outImportPath) {
			qualifying = append(qualifying, Diagnostic{
				Pos:      pos,
				Severity: Error,
				Message:  fmt.Sprintf("%s doesn't exist yet: generate the routes before linking to them", outImportPath),
			})
			continue
		}
	}

	if len(qualifying) > 0 {
		sortDiagnostics(qualifying)
		return qualifying[0], true
	}
	return Diagnostic{}, false
}

func parseUndefinedPkgMember(msg string) (ident, name string, ok bool) {
	msg = strings.TrimSpace(msg)
	const prefix = "undefined: "
	if !strings.HasPrefix(msg, prefix) {
		return "", "", false
	}
	target := strings.TrimPrefix(msg, prefix)
	parts := strings.Split(target, ".")
	if len(parts) != 2 {
		return "", "", false
	}
	ident, name = parts[0], parts[1]
	if !isGoIdent(ident) || !isGoIdent(name) || !token.IsExported(name) {
		return "", "", false
	}
	return ident, name, true
}

func isGoIdent(s string) bool {
	if s == "" || token.Lookup(s) != token.IDENT {
		return false
	}
	return token.IsIdentifier(s)
}

func isGeneratedRoutesImport(lpkg *packages.Package, dir, filename, ident, out, modDir, modPath, outImportPath string) bool {
	fileImports := findFileImports(lpkg, dir, absIn(dir, filename))
	for _, spec := range fileImports {
		impPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		var localName string
		if spec.Name != nil {
			localName = spec.Name.Name
		} else {
			if impPkg, ok := lpkg.Imports[impPath]; ok && impPkg.Name != "" {
				localName = impPkg.Name
			} else {
				localName = resolvePkgName(impPath, dir, modDir, modPath, out, outImportPath)
			}
		}
		if localName != ident {
			continue
		}

		pkgDir := resolvePkgDir(lpkg, impPath, dir, modDir, modPath, out, outImportPath)
		if pkgDir != "" {
			cleanPkgDir := filepath.Clean(pkgDir)
			if out != "" && cleanPkgDir == filepath.Clean(out) {
				return true
			}
			if hasRoutesJSON(cleanPkgDir) {
				return true
			}
		}
		if outImportPath != "" && impPath == outImportPath {
			return true
		}
	}
	return false
}

func findFileImports(lpkg *packages.Package, dir, absFile string) []*ast.ImportSpec {
	for _, f := range lpkg.Syntax {
		fPos := lpkg.Fset.Position(f.Pos())
		fName := fPos.Filename
		if !filepath.IsAbs(fName) {
			fName = filepath.Join(dir, fName)
		}
		if sameFilePath(fName, absFile) {
			return f.Imports
		}
	}
	fset := token.NewFileSet()
	if f, err := parser.ParseFile(fset, absFile, nil, parser.ImportsOnly); err == nil {
		return f.Imports
	}
	return nil
}

func sameFilePath(a, b string) bool {
	if a == b {
		return true
	}
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	if aReal, err := filepath.EvalSymlinks(a); err == nil {
		if bReal, err := filepath.EvalSymlinks(b); err == nil {
			return filepath.Clean(aReal) == filepath.Clean(bReal)
		}
	}
	return false
}

func resolvePkgDir(lpkg *packages.Package, impPath, dir, modDir, modPath, out, outImportPath string) string {
	if lpkg != nil {
		if impPkg, ok := lpkg.Imports[impPath]; ok && len(impPkg.GoFiles) > 0 {
			return filepath.Dir(impPkg.GoFiles[0])
		}
	}
	if outImportPath != "" && impPath == outImportPath && out != "" {
		return out
	}
	if modDir != "" && modPath != "" {
		if impPath == modPath {
			return modDir
		}
		if strings.HasPrefix(impPath, modPath+"/") {
			sub := strings.TrimPrefix(impPath, modPath+"/")
			return filepath.Join(modDir, filepath.FromSlash(sub))
		}
	}
	return ""
}

func resolvePkgName(impPath, dir, modDir, modPath, out, outImportPath string) string {
	pkgDir := resolvePkgDir(nil, impPath, dir, modDir, modPath, out, outImportPath)
	if pkgDir != "" {
		entries, err := os.ReadDir(pkgDir)
		if err == nil {
			var names []string
			for _, e := range entries {
				n := e.Name()
				if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
					continue
				}
				f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(pkgDir, n), nil, parser.PackageClauseOnly)
				if err == nil && !strings.HasSuffix(f.Name.Name, "_test") {
					names = append(names, f.Name.Name)
				}
			}
			if len(names) > 0 {
				slices.Sort(names)
				return names[0]
			}
		}
	}
	return path.Base(impPath)
}

func hasRoutesJSON(dir string) bool {
	if dir == "" {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "zz_") && strings.HasSuffix(e.Name(), ".routes.json") {
			return true
		}
	}
	return false
}

func findModuleInfo(startDir string) (modDir, modPath string) {
	cur := filepath.Clean(startDir)
	for {
		data, err := os.ReadFile(filepath.Join(cur, "go.mod"))
		if err == nil {
			for line := range strings.SplitSeq(string(data), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "module ") {
					return cur, strings.TrimSpace(strings.TrimPrefix(line, "module "))
				}
			}
			return cur, ""
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return "", ""
}

func computeOutImportPath(out, modDir, modPath string) string {
	if out == "" || modDir == "" || modPath == "" {
		return ""
	}
	if r, err := filepath.EvalSymlinks(modDir); err == nil {
		modDir = r
	}
	if r, err := filepath.EvalSymlinks(out); err == nil {
		out = r
	} else if r, err := filepath.EvalSymlinks(filepath.Dir(out)); err == nil {
		out = filepath.Join(r, filepath.Base(out))
	}
	rel, err := filepath.Rel(modDir, out)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	if rel == "." {
		return modPath
	}
	return path.Join(modPath, filepath.ToSlash(rel))
}

// hasGoFiles reports whether dir holds a non-test Go file.
func hasGoFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
			return true
		}
	}
	return false
}

// namesImport reports whether msg is an import failure naming exactly path
// (quoted, or followed by a space, a parenthesis, a colon or the end).
func namesImport(msg, path string) bool {
	if !strings.Contains(msg, "import") && !strings.Contains(msg, "package") {
		return false
	}
	for i := 0; ; {
		j := strings.Index(msg[i:], path)
		if j < 0 {
			return false
		}
		end := i + j + len(path)
		if end == len(msg) || strings.ContainsRune("\" ( ):", rune(msg[end])) {
			return true
		}
		i = end
	}
}
