package controllers

import (
	"bytes"
	"html/template"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
)

// announcementMarkdown renders administrator-authored notices. The renderer is
// deliberately kept in its safe mode: raw HTML blocks are omitted and
// javascript:/vbscript:/file:/data: links are not emitted, so a pasted notice
// cannot inject script into the console. Hard wraps keep single line breaks
// visible, which is what operators expect from a notice box.
var announcementMarkdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithRendererOptions(html.WithHardWraps()),
)

func renderAnnouncementMarkdown(source string) template.HTML {
	source = strings.TrimSpace(source)
	if source == "" {
		return ""
	}
	sourceBytes := []byte(source)
	doc := announcementMarkdown.Parser().Parse(text.NewReader(sourceBytes))
	// goldmark's safe mode compares URL prefixes case-sensitively, so
	// "JaVaScRiPt:alert(1)" would survive as a live link. Rewrite every
	// dangerous destination before rendering instead of trusting the case.
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch typed := node.(type) {
		case *ast.Link:
			if dangerousAnnouncementURL(typed.Destination) {
				typed.Destination = []byte("#")
			}
		case *ast.Image:
			if dangerousAnnouncementURL(typed.Destination) {
				typed.Destination = []byte("#")
			}
		case *ast.AutoLink:
			// goldmark's autolink renderer writes href unconditionally, so a
			// dangerous target has to be demoted to plain text.
			if dangerousAnnouncementURL(typed.URL(sourceBytes)) {
				if parent := typed.Parent(); parent != nil {
					parent.ReplaceChild(parent, typed, ast.NewString(typed.Label(sourceBytes)))
				}
			}
		}
		return ast.WalkContinue, nil
	})
	var buffer bytes.Buffer
	if err := announcementMarkdown.Renderer().Render(&buffer, sourceBytes, doc); err != nil {
		return template.HTML(template.HTMLEscapeString(source))
	}
	return template.HTML(buffer.String())
}

// dangerousAnnouncementURL reports whether a link target could execute script
// in the console. Browsers ignore embedded whitespace and control characters in
// a scheme, so they are stripped before the prefix check.
func dangerousAnnouncementURL(destination []byte) bool {
	cleaned := make([]byte, 0, len(destination))
	for _, char := range destination {
		if char <= ' ' || char == 0x7f {
			continue
		}
		if char >= 'A' && char <= 'Z' {
			char += 'a' - 'A'
		}
		cleaned = append(cleaned, char)
	}
	value := string(cleaned)
	for _, prefix := range []string{"javascript:", "vbscript:", "file:", "data:"} {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}
