package prose

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var goDirective = regexp.MustCompile(`^(?:(?:line|extern|export)[ \t]|[a-z0-9]+:[a-z0-9]|[ \t]*(?:\+build\b|go:|nolint\b|lint:|#cgo\b|Code generated .* DO NOT EDIT\.))`)

// ScanGo checks one comment at a time. Comment.Text drops carriage returns,
// so only the start offset comes from the syntax tree.
func (m *Matcher) ScanGo(source string) ([]Match, []Directive, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, errors.New("invalid Go source")
	}
	preambles := cgoPreambles(file)
	var hits []Match
	var directives []Directive
	for _, group := range file.Comments {
		if preambles[group] {
			continue
		}
		for _, comment := range group.List {
			start := files.PositionFor(comment.Pos(), false).Offset + 2
			body := source[start:]
			if source[start-1] == '/' {
				if end := strings.IndexByte(body, '\n'); end >= 0 {
					body = body[:end+1]
				}
			} else {
				body, _, _ = strings.Cut(body, "*/")
			}
			if goDirective.MatchString(body) {
				continue
			}
			found, scopes := m.scanComment(body, start)
			for _, h := range found {
				h.Start += start
				h.End += start
				hits = append(hits, h)
			}
			for _, d := range scopes {
				d.Start += start
				d.End += start
				directives = append(directives, d)
			}
		}
	}
	return hits, directives, nil
}

func (m *Matcher) scanComment(body string, start int) ([]Match, []Directive) {
	if m.enterField != nil {
		defer m.enterField(start)()
	}
	return m.scanDocument(body, start)
}

func cgoPreambles(file *ast.File) map[*ast.CommentGroup]bool {
	preambles := make(map[*ast.CommentGroup]bool)
	for _, decl := range file.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.IMPORT {
			break
		}
		for _, spec := range group.Specs {
			imp := spec.(*ast.ImportSpec)
			if path, _ := strconv.Unquote(imp.Path.Value); path == "C" {
				if imp.Doc != nil {
					preambles[imp.Doc] = true
				} else if len(group.Specs) == 1 {
					preambles[group.Doc] = true
				}
			}
		}
	}
	return preambles
}

// ScanGoStrings checks each Go string literal in isolation.
func (m *Matcher) ScanGoStrings(source string) ([]Match, []Directive, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, errors.New("invalid Go source")
	}
	var hits []Match
	ast.PreorderStack(file, nil, func(node ast.Node, stack []ast.Node) bool {
		lit, ok := node.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		switch stack[len(stack)-1].(type) {
		case *ast.ImportSpec, *ast.Field:
			return false // Import path or struct tag.
		}
		start := files.PositionFor(lit.Pos(), false).Offset + 1
		var cursor messageCursor
		if lit.Value[0] == '`' {
			// The parser drops carriage returns from raw string literals.
			cursor.raw, _, _ = strings.Cut(source[start:], "`")
			cursor.value = cursor.raw
		} else {
			cursor.raw = lit.Value[1 : len(lit.Value)-1]
			value, err := strconv.Unquote(lit.Value)
			if err != nil || !utf8.ValidString(value) {
				return false
			}
			cursor.value = value
		}
		hits = append(hits, m.scanMessage(&cursor, start)...)
		return false
	})
	return hits, nil, nil
}
