package tool

import (
	"bytes"
	"strings"
	"unicode"

	xhtml "golang.org/x/net/html"
)

// htmlToMarkdown reads a page as Markdown: headings, links, emphasis and code
// keep enough of their shape for the model to follow the page.
func htmlToMarkdown(source string) string {
	return convertHTML(source, true)
}

// htmlToText reads a page as plain text, with block boundaries as line
// breaks.
func htmlToText(source string) string {
	return convertHTML(source, false)
}

func convertHTML(source string, markdown bool) string {
	doc, err := xhtml.Parse(strings.NewReader(source))
	if err != nil {
		return ""
	}
	w := &htmlTextWriter{markdown: markdown}
	w.walk(doc)
	return strings.TrimSpace(w.buf.String())
}

// htmlTextWriter turns parsed nodes into text. Whitespace outside pre blocks
// collapses, so markup indentation does not reach the model.
type htmlTextWriter struct {
	buf          bytes.Buffer
	last         byte
	markdown     bool
	pre          int
	pendingSpace bool
}

// raw writes text after the space the previous word left pending, so an
// inline marker does not join two words.
func (w *htmlTextWriter) raw(text string) {
	if text == "" {
		return
	}
	if w.pre == 0 {
		w.flushSpace()
	}
	w.write(text)
}

// write writes text exactly as given.
func (w *htmlTextWriter) write(text string) {
	if text == "" {
		return
	}
	w.buf.WriteString(text)
	w.last = text[len(text)-1]
}

// flushSpace writes the space a word boundary asked for, unless the line
// already ends in one.
func (w *htmlTextWriter) flushSpace() {
	if !w.pendingSpace {
		return
	}
	w.pendingSpace = false
	if w.buf.Len() > 0 && w.last != '\n' && w.last != ' ' {
		w.buf.WriteByte(' ')
		w.last = ' '
	}
}

func (w *htmlTextWriter) rune(r rune) {
	w.buf.WriteRune(r)
	if r < 128 {
		w.last = byte(r)
	} else {
		// line only compares ASCII, so a multi-byte rune is any other byte.
		w.last = 0
	}
}

func (w *htmlTextWriter) text(text string) {
	if w.pre > 0 {
		w.raw(text)
		return
	}
	for _, r := range text {
		if unicode.IsSpace(r) {
			w.pendingSpace = true
			continue
		}
		w.flushSpace()
		w.rune(r)
	}
}

// line ends the current line and starts the next, without doubling a break.
func (w *htmlTextWriter) line() {
	w.pendingSpace = false
	for w.buf.Len() > 0 && (w.last == ' ' || w.last == '\t' || w.last == '\r') {
		w.buf.Truncate(w.buf.Len() - 1)
		if w.buf.Len() == 0 {
			w.last = 0
		} else {
			w.last = w.buf.Bytes()[w.buf.Len()-1]
		}
	}
	if w.buf.Len() > 0 && w.last != '\n' {
		w.buf.WriteByte('\n')
		w.last = '\n'
	}
}

func (w *htmlTextWriter) children(n *xhtml.Node) {
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		w.walk(child)
	}
}

func (w *htmlTextWriter) walk(n *xhtml.Node) {
	switch n.Type {
	case xhtml.TextNode:
		w.text(n.Data)
		return
	case xhtml.ElementNode:
	default:
		w.children(n)
		return
	}
	tag := strings.ToLower(n.Data)
	if skipHTMLTag(tag) {
		return
	}
	switch tag {
	case "br":
		w.line()
	case "pre":
		w.preBlock(n)
	case "li":
		w.line()
		w.raw(w.listBullet(n))
		w.children(n)
		w.line()
	case "p", "div", "section", "article", "header", "footer", "main", "aside",
		"nav", "figure", "figcaption", "blockquote", "dl", "dt", "dd", "form":
		w.line()
		w.children(n)
		w.line()
	case "ul", "ol":
		w.line()
		w.children(n)
		w.line()
	case "tr":
		w.line()
		w.children(n)
		w.line()
	case "td", "th":
		w.text(" ")
		w.children(n)
		if w.markdown {
			w.raw(" |")
		}
	case "hr":
		w.line()
		if w.markdown {
			w.raw("---")
		}
		w.line()
	case "h1", "h2", "h3", "h4", "h5", "h6":
		w.line()
		if w.markdown {
			level := int(tag[1] - '0')
			w.raw(strings.Repeat("#", level) + " ")
		}
		w.children(n)
		w.line()
	case "a":
		if w.markdown {
			if href := attr(n, "href"); href != "" {
				w.raw("[")
				w.pendingSpace = false
				w.children(n)
				w.pendingSpace = false
				w.write("](" + href + ")")
				return
			}
		}
		w.children(n)
	case "strong", "b":
		w.emphasis(n, "**")
	case "em", "i":
		w.emphasis(n, "*")
	case "del", "s":
		w.emphasis(n, "~~")
	case "code":
		if w.pre == 0 && w.markdown {
			w.raw("`")
			w.pendingSpace = false
			w.children(n)
			w.pendingSpace = false
			w.write("`")
			return
		}
		w.children(n)
	case "img":
		alt := attr(n, "alt")
		src := attr(n, "src")
		switch {
		case w.markdown && src != "":
			w.raw("![" + alt + "](" + src + ")")
		case alt != "":
			w.text(alt)
		}
	default:
		w.children(n)
	}
}

func (w *htmlTextWriter) emphasis(n *xhtml.Node, marker string) {
	if !w.markdown {
		w.children(n)
		return
	}
	w.raw(marker)
	w.pendingSpace = false
	w.children(n)
	w.pendingSpace = false
	w.write(marker)
}

// preBlock keeps a code block's whitespace, as a fenced block in Markdown.
func (w *htmlTextWriter) preBlock(n *xhtml.Node) {
	w.line()
	code := strings.Trim(rawText(n), "\r\n")
	if w.markdown {
		w.raw("```\n")
		w.raw(code)
		w.raw("\n```")
	} else if code != "" {
		w.raw(code)
	}
	w.line()
}

func (w *htmlTextWriter) listBullet(n *xhtml.Node) string {
	if w.markdown {
		if parent := n.Parent; parent != nil && strings.EqualFold(parent.Data, "ol") {
			return "1. "
		}
		return "- "
	}
	return "• "
}

func rawText(n *xhtml.Node) string {
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(node *xhtml.Node) {
		if node.Type == xhtml.TextNode {
			b.WriteString(node.Data)
			return
		}
		if node.Type == xhtml.ElementNode && strings.EqualFold(node.Data, "br") {
			b.WriteString("\n")
			return
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(n)
	return b.String()
}

func attr(n *xhtml.Node, name string) string {
	for _, item := range n.Attr {
		if strings.EqualFold(item.Key, name) {
			return strings.TrimSpace(item.Val)
		}
	}
	return ""
}

func skipHTMLTag(tag string) bool {
	switch tag {
	case "head", "script", "style", "noscript", "template", "svg", "canvas",
		"iframe", "object", "embed", "meta", "link":
		return true
	}
	return false
}
