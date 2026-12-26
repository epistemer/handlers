// Package directive parses, validates, and type-checks //h: route directives
// on Go handler methods according to docs/interface.md (§4, §5, §13.3).
package directive

import (
	"fmt"
	"go/token"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Severity indicates whether a Diagnostic is an error or a warning.
type Severity uint8

const (
	Error Severity = iota + 1
	Warning
)

// Diagnostic is a single rule-engine finding at a source position.
type Diagnostic struct {
	Pos      token.Position // file, line, column (1-based)
	Severity Severity
	Message  string
}

// String formats the diagnostic as "<file>:<line>:<col>: <message>",
// with " (warning)" appended for warnings.
func (d Diagnostic) String() string {
	s := fmt.Sprintf("%s:%d:%d: %s", d.Pos.Filename, d.Pos.Line, d.Pos.Column, d.Message)
	if d.Severity == Warning {
		s += " (warning)"
	}
	return s
}

// Param describes a path parameter of a handler method.
type Param struct {
	Name       string
	Label      string
	LabelSet   bool
	ImportPath string // "" for predeclared types
	PkgName    string // "" for predeclared types
	TypeName   string // "<pkgname>.<Name>" or predeclared name
	Parse      string // "text" or underlying basic type name
	From       string // the source route's key, from h:param <name> from <key>; "" when not given
	FromPos    token.Position
	Pos        token.Position
}

// Route describes a validated handler method and its directives.
type Route struct {
	Handler  string // method name
	Key      string
	Method   string
	Path     string
	Desc     string
	Auth     string // "", "public", "session", "unverified"
	Perm     string // "" when not given
	PermText string // "" when not given
	// PermName and PermFrom are an imported permission, "h:perm <Name>
	// from <package>" (A15): the exported variable and the name the
	// handler's file imports its package by. Types resolves PermFrom into
	// PermImport and PermPkgName; all "" when not given.
	PermName     string
	PermFrom     string
	PermImport   string
	PermPkgName  string
	PermPos      token.Position // the h:perm line; zero when not given
	View, Search bool
	MaxBody      int64          // bytes; 0 when not given
	Within       time.Duration  // h:within (A11); 0 when not given
	Params       []Param        // signature order, after w and r
	Pos          token.Position // the func keyword
}

// Package holds the parsed routes of one Go handler package.
type Package struct {
	Dir    string
	Name   string
	Type   string // receiver type all handlers belong to
	Routes []Route
}

var (
	keyPattern      = regexp.MustCompile(`^[a-z0-9][A-Za-z0-9_]*(\.[a-z0-9][A-Za-z0-9_]*)*$`)
	bodySizePattern = regexp.MustCompile(`^([1-9][0-9]*)(B|KiB|MiB|GiB)$`)
)

// ParseBodySize parses s as a body size matching ^[1-9][0-9]*(B|KiB|MiB|GiB)$
// whose byte count fits in int64. If valid, it returns the byte count and "".
// Otherwise it returns 0 and the diagnostic message prefixed with prefix
// (e.g. "h:body" or "x-max-body").
func ParseBodySize(s, prefix string) (int64, string) {
	m := bodySizePattern.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Sprintf(`%s: %q is not a size: write a positive whole number and B, KiB, MiB or GiB, as 20MiB`, prefix, s)
	}
	var shift uint
	switch m[2] {
	case "B":
		shift = 0
	case "KiB":
		shift = 10
	case "MiB":
		shift = 20
	case "GiB":
		shift = 30
	}
	const maxInt64 = int64(^uint64(0) >> 1)
	maxN := maxInt64 >> shift
	var n int64
	for i := 0; i < len(m[1]); i++ {
		d := int64(m[1][i] - '0')
		if n > (maxN-d)/10 {
			return 0, fmt.Sprintf(`%s: %q is larger than a body can be`, prefix, s)
		}
		n = n*10 + d
	}
	return n << shift, ""
}

// MaxWithin is the longest window h:within takes.
const MaxWithin = 24 * time.Hour

// ParseWithin parses the value of h:within or x-within (A11): a duration in
// Go's syntax that is a whole number of seconds, from one second to 24 hours.
// If valid, it returns the duration and "". Otherwise it returns 0 and the
// diagnostic message prefixed with prefix (e.g. "h:within" or "x-within").
func ParseWithin(s, prefix string) (time.Duration, string) {
	d, err := time.ParseDuration(s)
	if err != nil || d%time.Second != 0 {
		return 0, fmt.Sprintf(`%s: %q is not a window: write a whole number of seconds with a unit, as 5m`, prefix, s)
	}
	if d < time.Second || d > MaxWithin {
		return 0, fmt.Sprintf(`%s: %q is outside 1s to 24h`, prefix, s)
	}
	return d, ""
}

// PermValue holds the parsed parts of a perm or x-permission directive.
// Either Key is set (a permission this package declares, with an optional
// Text) or Name and From are (A15: a permission declared elsewhere, imported
// by its Go variable).
type PermValue struct {
	Key  string
	Text string
	// Name is the exported variable of an imported permission, and From
	// its package: for h:perm the name the handler's file imports it by,
	// for x-permission its import path.
	Name string
	From string
}

// goRefPattern is the retired Go form, <package>.<Name>. A key can't match
// it, since a key's segments don't start with a capital letter.
var goRefPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\.[A-Z][A-Za-z0-9_]*$`)

// isExportedName reports whether s is an exported Go identifier.
func isExportedName(s string) bool {
	return token.IsIdentifier(s) && token.IsExported(s)
}

// isPackageName reports whether s can name an imported package in a file.
func isPackageName(s string) bool {
	return token.IsIdentifier(s) && !token.IsKeyword(s) && s != "_"
}

// importPathPattern is a loose Go import path: slash-separated elements of
// letters, digits and the punctuation module paths allow.
var importPathPattern = regexp.MustCompile(`^[A-Za-z0-9_.~+-]+(/[A-Za-z0-9_.~+-]+)*$`)

// ParsePerm parses s according to the grammar:
//
//	<key>
//	<key> <text>
//	<Name> from <package>
//
// The last form imports a permission declared elsewhere by its exported Go
// variable (A15). For h:perm, <package> is the name the handler's file
// imports the package by; for x-permission, which has no imports, it is the
// package's import path. prefix is "h:perm" or "x-permission". If invalid,
// it returns a non-empty diagnostic message.
func ParsePerm(s, prefix string) (PermValue, string) {
	s = strings.TrimSpace(s)
	head := prefix + ":"
	if prefix != "h:perm" {
		head = prefix
	}
	if s == "" {
		return PermValue{}, fmt.Sprintf("%s %q is not a key", head, "")
	}
	fields := strings.Fields(s)
	first := fields[0]
	pkgWord := "<package>"
	if prefix != "h:perm" {
		pkgWord = "<import path>"
	}

	// The retired forms, with the line to write instead.
	if goRefPattern.MatchString(first) {
		qual, name, _ := strings.Cut(first, ".")
		if prefix == "h:perm" {
			return PermValue{}, fmt.Sprintf("h:perm %s: write \"h:perm %s from %s\"", first, name, qual)
		}
		return PermValue{}, fmt.Sprintf("%s %s: write \"%s from %s\"", prefix, first, name, pkgWord)
	}
	if IsValidKey(first) && len(fields) > 1 && fields[1] == "from" {
		pkg := pkgWord
		if len(fields) == 3 {
			pkg = fields[2]
		}
		if pkg == "-" {
			// v0.8.0's "from -" (A17) named a key declared outside the routes
			// packages; the typed import replaces it (one form, v0.9.0).
			if prefix == "h:perm" {
				return PermValue{}, fmt.Sprintf("h:perm %s from -: import the permission by the Go variable that declares it: write \"h:perm %s from <package>\", with the package that declares it", first, permGoName(first))
			}
			return PermValue{}, fmt.Sprintf("%s %s from -: import the permission by the Go variable that declares it: write \"%s from <import path>\", with the package that declares it", prefix, first, permGoName(first))
		}
		if prefix == "h:perm" {
			return PermValue{}, fmt.Sprintf("h:perm %s from %s: import the permission by its Go variable: write \"h:perm %s from %s\"", first, pkg, permGoName(first), pkg)
		}
		return PermValue{}, fmt.Sprintf("%s %s from %s: import the permission by its Go variable: write \"%s from %s\"", prefix, first, pkg, permGoName(first), pkgWord)
	}

	if isExportedName(first) {
		line := first + " from " + pkgWord
		if prefix == "h:perm" {
			line = "h:perm " + line
		}
		switch {
		case len(fields) == 1 || fields[1] != "from":
			return PermValue{}, fmt.Sprintf("%s %q is not a key; to import a permission, write %q", head, first, line)
		case len(fields) == 2:
			return PermValue{}, fmt.Sprintf("%s %s from: write %q", prefix, first, line)
		case len(fields) > 3:
			return PermValue{}, fmt.Sprintf("%s %s: write %q, with nothing after", prefix, first, line)
		}
		from := fields[2]
		if prefix == "h:perm" {
			if !isPackageName(from) {
				return PermValue{}, fmt.Sprintf("h:perm %s from %s: %q is not a package name", first, from, from)
			}
		} else if !importPathPattern.MatchString(from) {
			return PermValue{}, fmt.Sprintf("%s %s from %s: %q is not an import path", prefix, first, from, from)
		}
		return PermValue{Name: first, From: from}, ""
	}

	if !IsValidKey(first) {
		return PermValue{}, fmt.Sprintf("%s %q is not a key", head, first)
	}
	if len(fields) == 1 {
		return PermValue{Key: first}, ""
	}
	text := strings.TrimSpace(s[len(first):])
	return PermValue{Key: first, Text: text}, ""
}

// IsValidKey reports whether s matches the routes/v1 key grammar.
func IsValidKey(s string) bool {
	return keyPattern.MatchString(s)
}

func isValidKey(s string) bool {
	return IsValidKey(s)
}

// IsReservedGenName reports whether name is a package-level identifier
// declared by every generated routes package.
func IsReservedGenName(name string) bool {
	return reservedGenNames[name]
}

// SplitWords splits name at '.', '_', '-' and lower-to-upper case transitions
// (keeping a run of capitals together as one word).
func SplitWords(name string) []string {
	var words []string
	var cur []rune

	flush := func() {
		if len(cur) > 0 {
			words = append(words, string(cur))
			cur = cur[:0]
		}
	}

	runes := []rune(name)
	for i, r := range runes {
		if r == '.' || r == '_' || r == '-' {
			flush()
			continue
		}
		if len(cur) > 0 && unicode.IsUpper(r) {
			prev := cur[len(cur)-1]
			nextIsLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || (unicode.IsUpper(prev) && nextIsLower) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return words
}

// Readable converts a key or identifier name into human-readable title text
// (§13.3): split at '.', '_', '-' and lower-to-upper transitions (a run of
// capitals is one word), each word's first letter upper-cased, joined with spaces.
func Readable(name string) string {
	words := SplitWords(name)
	for i, w := range words {
		words[i] = upperFirst(w)
	}
	return strings.Join(words, " ")
}

func permGoName(key string) string {
	parts := strings.FieldsFunc(key, func(r rune) bool {
		return r == '.' || r == '_' || r == '-'
	})
	var b strings.Builder
	b.WriteString("Perm")
	for _, p := range parts {
		b.WriteString(upperFirst(p))
	}
	return b.String()
}

func upperFirst(s string) string {
	if s == "" {
		return ""
	}
	runes := []rune(s)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func sortDiagnostics(diags []Diagnostic) {
	sort.Slice(diags, func(i, j int) bool {
		a, b := diags[i], diags[j]
		if a.Pos.Filename != b.Pos.Filename {
			return a.Pos.Filename < b.Pos.Filename
		}
		if a.Pos.Line != b.Pos.Line {
			return a.Pos.Line < b.Pos.Line
		}
		if a.Pos.Column != b.Pos.Column {
			return a.Pos.Column < b.Pos.Column
		}
		return a.Message < b.Message
	})
}

type wildcard struct {
	name   string
	isRest bool
}

func extractWildcards(path string) []wildcard {
	if path == "" || path == "/" {
		return nil
	}
	var out []wildcard
	for seg := range strings.SplitSeq(strings.TrimPrefix(path, "/"), "/") {
		if !strings.HasPrefix(seg, "{") || !strings.HasSuffix(seg, "}") {
			continue
		}
		inner := seg[1 : len(seg)-1]
		isRest := false
		name := inner
		if strings.HasSuffix(inner, "...") {
			isRest = true
			name = strings.TrimSuffix(inner, "...")
		}
		if name != "" {
			out = append(out, wildcard{name: name, isRest: isRest})
		}
	}
	return out
}
