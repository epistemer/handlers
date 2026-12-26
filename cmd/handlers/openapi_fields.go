package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/getkin/kin-openapi/openapi3"
)

// specFields collects the names that a document's operations read a request's
// values under (A19): its parameters, and the properties of its bodies.
type specFields struct {
	byVar  map[string]specField
	addErr func(loc, msg string)
}

type specField struct {
	path, loc string
}

// fieldPrefixes are the constants' prefixes by where a name is sent. A header
// and a body property may differ only in how they are written
// (Idempotency-Key, idempotencyKey), so each place has its own.
var fieldPrefixes = map[string]string{
	openapi3.ParameterInPath:   "Field",
	openapi3.ParameterInQuery:  "Field",
	openapi3.ParameterInHeader: "Header",
	openapi3.ParameterInCookie: "Cookie",
}

func newSpecFields(addErr func(loc, msg string)) *specFields {
	return &specFields{byVar: make(map[string]specField), addErr: addErr}
}

// operation adds what one operation reads.
func (f *specFields) operation(loc string, pi *openapi3.PathItem, op *openapi3.Operation) {
	for _, ref := range slices.Concat(pi.Parameters, op.Parameters) {
		if ref == nil || ref.Value == nil || fieldPrefixes[ref.Value.In] == "" {
			continue
		}
		p := ref.Value
		f.add(loc, fieldPrefixes[p.In], p.Name, goFieldName(p.Name, ref.Extensions, p.Extensions))
	}
	if op.RequestBody == nil || op.RequestBody.Value == nil {
		return
	}
	content := op.RequestBody.Value.Content
	for _, mime := range slices.Sorted(maps.Keys(content)) {
		if mt := content[mime]; mt != nil {
			f.properties(loc, mt.Schema, "", "", nil)
		}
	}
}

// properties adds a schema's properties, those of a nested object under its own
// name and a dot, which the Go name has as an underscore: device.id is
// Device_Id, beside a deviceId of its own. An array's elements are under the array's name, and a property
// that only answers have (readOnly) isn't sent. in holds the schemas around this
// one, where a schema that holds itself stops.
func (f *specFields) properties(loc string, ref *openapi3.SchemaRef, path, goPath string, in []*openapi3.Schema) {
	if ref == nil || ref.Value == nil || slices.Contains(in, ref.Value) {
		return
	}
	s := ref.Value
	in = append(slices.Clip(in), s)
	for _, name := range slices.Sorted(maps.Keys(s.Properties)) {
		p := s.Properties[name]
		if p == nil || p.Value == nil || p.Value.ReadOnly {
			continue
		}
		at, goAt := name, goFieldName(name, p.Extensions, p.Value.Extensions)
		if path != "" {
			at, goAt = path+"."+name, goPath+"_"+goAt
		}
		f.add(loc, "Field", at, goAt)
		f.properties(loc, p, at, goAt, in)
	}
	f.properties(loc, s.Items, path, goPath, in)
	for _, part := range slices.Concat(s.AllOf, s.AnyOf, s.OneOf) {
		f.properties(loc, part, path, goPath, in)
	}
}

func (f *specFields) add(loc, prefix, path, goName string) {
	name := prefix + goName
	if goName == "" || !isGoIdentifier(name) {
		f.addErr(loc, fmt.Sprintf("field %q gives no Go name: set x-go-name on it", path))
		return
	}
	if prev, ok := f.byVar[name]; ok && prev.path != path {
		f.addErr(loc, fmt.Sprintf("fields %q and %q (at %s) both give the Go name %s: set x-go-name on one", path, prev.path, prev.loc, name))
	} else if !ok {
		f.byVar[name] = specField{path: path, loc: loc}
	}
}

func (f *specFields) docs() []fieldDoc {
	docs := make([]fieldDoc, 0, len(f.byVar))
	for _, name := range slices.Sorted(maps.Keys(f.byVar)) {
		docs = append(docs, fieldDoc{Var: name, Path: f.byVar[name].path})
	}
	return docs
}

// goFieldName is a field's Go name: x-go-name, which oapi-codegen reads too, else
// the name's words, each with its first letter upper-cased.
func goFieldName(name string, extensions ...map[string]any) string {
	for _, e := range extensions {
		if s, ok := e["x-go-name"].(string); ok {
			return upperFirst(s)
		}
	}
	var b strings.Builder
	for word := range strings.FieldsFuncSeq(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		b.WriteString(upperFirst(word))
	}
	return b.String()
}
