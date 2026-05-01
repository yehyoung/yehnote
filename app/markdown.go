package main

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

var mdRenderer = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM,
		extension.Footnote,
		extension.DefinitionList,
		extension.Typographer,
	),
	goldmark.WithParserOptions(
		parser.WithAutoHeadingID(),
	),
	goldmark.WithRendererOptions(
		html.WithUnsafe(), // sanitized below
	),
)

// mdPolicy is built on top of the strict UGC policy. We re-allow class
// attributes on <code>/<pre> for syntax highlight + mermaid, and ids on
// headings for anchor links.
var mdPolicy = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	classRE := regexp.MustCompile(`^(language-[a-zA-Z0-9_-]+|mermaid|hljs[\w-]*)$`)
	p.AllowAttrs("class").Matching(classRE).OnElements("code", "pre")
	idRE := regexp.MustCompile(`^[a-zA-Z][\w:.-]*$`)
	p.AllowAttrs("id").Matching(idRE).OnElements("h1", "h2", "h3", "h4", "h5", "h6")
	// Allow data-* on <code> too (sometimes used by client-side highlighters)
	p.AllowDataAttributes()
	return p
}()

func renderMarkdown(md string) (string, error) {
	var buf bytes.Buffer
	if err := mdRenderer.Convert([]byte(md), &buf); err != nil {
		return "", err
	}
	return mdPolicy.Sanitize(buf.String()), nil
}

var (
	rePreviewCodeFence  = regexp.MustCompile("(?s)```.*?```")
	rePreviewMathBlock  = regexp.MustCompile(`(?s)\$\$.*?\$\$`)
	rePreviewMathInline = regexp.MustCompile(`\$[^$\n]+\$`)
	rePreviewImg        = regexp.MustCompile(`!\[[^\]]*\]\([^)]+\)`)
	rePreviewLink       = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	rePreviewHeader     = regexp.MustCompile(`(?m)^#{1,6}\s+`)
	rePreviewHR         = regexp.MustCompile(`(?m)^\s*[-*_]{3,}\s*$`)
	rePreviewTableRow   = regexp.MustCompile(`(?m)^\s*\|.*\|\s*$`)
	rePreviewBold       = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	// run AFTER bold, so no `**` remains; simple form won't eat surrounding chars
	rePreviewItalic = regexp.MustCompile(`\*([^*\n]+)\*`)
	// __underscore__ italic/bold from CommonMark
	rePreviewBoldUnder   = regexp.MustCompile(`__([^_\n]+)__`)
	rePreviewItalicUnder = regexp.MustCompile(`_([^_\n]+)_`)
	rePreviewStrike      = regexp.MustCompile(`~~([^~]+)~~`)
	rePreviewMark        = regexp.MustCompile(`==([^=\n]+)==`)
	rePreviewInline      = regexp.MustCompile("`([^`\n]+)`")
	rePreviewBlockquote  = regexp.MustCompile(`(?m)^>\s*`)
	rePreviewSpaces      = regexp.MustCompile(`\s+`)
)

var (
	reSlideHoriz = regexp.MustCompile(`(?m)^---\s*$`)
	reSlideVert  = regexp.MustCompile(`(?m)^----\s*$`)
)

// splitSlides parses a markdown document into slides for reveal.js.
//   '---'  on its own line splits horizontal slides.
//   '----' on its own line splits vertical slides within a horizontal slide.
// Returns a [][]string where the outer slice is horizontal slides and each
// inner slice is the vertical stack for that horizontal slide.
func splitSlides(md string) [][]string {
	horiz := reSlideHoriz.Split(md, -1)
	out := make([][]string, 0, len(horiz))
	for _, h := range horiz {
		vert := reSlideVert.Split(h, -1)
		trimmed := make([]string, 0, len(vert))
		for _, v := range vert {
			v = strings.TrimSpace(v)
			if v != "" {
				trimmed = append(trimmed, v)
			}
		}
		if len(trimmed) > 0 {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		out = [][]string{{"# 空投影片\n\n（沒有內容）"}}
	}
	return out
}

// mdToPreview produces a plain-text preview of up to maxRunes characters
// from the given markdown source. Strips fenced code, math blocks, images,
// tables, horizontal rules, links, headers, emphasis (bold/italic/strike/
// mark), inline code, and collapses whitespace.
func mdToPreview(md string, maxRunes int) string {
	s := md
	// Block-level removals first.
	s = rePreviewCodeFence.ReplaceAllString(s, "")
	s = rePreviewMathBlock.ReplaceAllString(s, "")
	s = rePreviewTableRow.ReplaceAllString(s, "")
	s = rePreviewHR.ReplaceAllString(s, "")
	// Inline-level. Order matters: bold before italic so we don't consume
	// the inner `*` of `**X**` as italic. Then strike, mark, inline code.
	s = rePreviewMathInline.ReplaceAllString(s, "")
	s = rePreviewImg.ReplaceAllString(s, "")
	s = rePreviewLink.ReplaceAllString(s, "$1")
	s = rePreviewHeader.ReplaceAllString(s, "")
	s = rePreviewBold.ReplaceAllString(s, "$1")
	s = rePreviewItalic.ReplaceAllString(s, "$1")
	s = rePreviewBoldUnder.ReplaceAllString(s, "$1")
	s = rePreviewItalicUnder.ReplaceAllString(s, "$1")
	s = rePreviewStrike.ReplaceAllString(s, "$1")
	s = rePreviewMark.ReplaceAllString(s, "$1")
	s = rePreviewInline.ReplaceAllString(s, "$1")
	s = rePreviewBlockquote.ReplaceAllString(s, "")
	s = rePreviewSpaces.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)

	runes := []rune(s)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	return s
}
