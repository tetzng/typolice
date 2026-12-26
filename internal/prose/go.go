package prose

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/scanner"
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
			offset := files.PositionFor(comment.Pos(), false).Offset
			hits, directives = m.appendComment(source, offset, hits, directives)
		}
	}
	return hits, directives, nil
}

// ScanLineComments accepts fragments with complete Go tokens. Requiring
// a space after // excludes URL delimiters and compact directives.
func (m *Matcher) ScanLineComments(source string) ([]Match, []Directive, error) {
	// Go treats a bare CR as part of the comment, which can expose code
	// on the next line in fragments that use CR as a line ending.
	if strings.Count(source, "\r") != strings.Count(source, "\r\n") {
		return nil, nil, errors.New("invalid line comment fragment")
	}
	file := token.NewFileSet().AddFile("", -1, len(source))
	var lexer scanner.Scanner
	lexer.Init(file, []byte(source), nil, scanner.ScanComments)
	var hits []Match
	var directives []Directive
	for {
		pos, tok, _ := lexer.Scan()
		if lexer.ErrorCount != 0 {
			return nil, nil, errors.New("invalid line comment fragment")
		}
		if tok == token.EOF {
			return hits, directives, nil
		}
		if tok == token.COMMENT {
			offset := file.Offset(pos)
			if strings.HasPrefix(source[offset:], "// ") {
				hits, directives = m.appendComment(source, offset, hits, directives)
			}
		}
	}
}

func (m *Matcher) appendComment(source string, offset int, hits []Match, directives []Directive) ([]Match, []Directive) {
	start := offset + 2
	body := source[start:]
	if source[start-1] == '/' {
		if end := strings.IndexByte(body, '\n'); end >= 0 {
			body = body[:end+1]
		}
	} else {
		body, _, _ = strings.Cut(body, "*/")
	}
	if goDirective.MatchString(body) {
		return hits, directives
	}
	if m.enterField != nil {
		defer m.enterField(start)()
	}
	found, scopes := m.scanDocument(body, start)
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
	return hits, directives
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
