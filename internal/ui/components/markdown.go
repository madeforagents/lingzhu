package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/syntax"
)

// MarkdownTheme returns how a reply's Markdown looks: OpenCode's prose, which reads at 14px with roomy lines and small headings, and its code blocks on the surface.
func MarkdownTheme() *markdown.Theme {
	heading := markdown.HeadingStyle{Size: 1, Weight: 530, Color: s.Palette.TextMuted, Top: 1.43, Bottom: 0.57}
	return &markdown.Theme{
		FontSize:       14,
		LineHeight:     1.6,
		CodeLineHeight: 1.55,
		Text:           s.Palette.Text,
		Muted:          s.Palette.TextMuted,
		Link:           s.Palette.Accent,
		Strong:         s.Palette.Text,
		StrongWeight:   600,
		Code:           s.Palette.Text,
		CodeBackground: s.Palette.Text.Alpha(0.08),
		CodeSize:       0.93,
		InlineCodeSize: 0.93,
		BlockSpacing:   0.86,
		ItemSpacing:    0.4,
		ListIndent:     2.3,
		Headings: [6]markdown.HeadingStyle{
			{Size: 1.21, Weight: 600, Top: 2, Bottom: 0.86},
			{Size: 1.07, Weight: 600, Top: 1.71, Bottom: 0.71},
			{Size: 1, Weight: 670, Top: 1.43, Bottom: 0.57},
			heading, heading, heading,
		},
		QuoteBar:            s.Palette.Border,
		QuoteText:           s.Palette.TextMuted,
		QuoteBarWidth:       1,
		Rule:                s.Palette.Border,
		CodeBlockBackground: s.Palette.Surface,
		CodeBlockBorder:     s.Palette.Border,
		CodeBlockRadius:     6,
		CodeBlockPadding:    0.86,
		CodeColors:          CodeColors(),
		TableBorder:         s.Palette.Border,
		TableHeader:         s.Palette.Background,
		TableCellPadding:    [2]float32{0.86, 0.57},
		TableMaxColumn:      24,
		Checkbox:            s.Palette.Accent,
	}
}

// MutedMarkdownTheme is the reply prose theme in muted ink for thought bodies.
func MutedMarkdownTheme() *markdown.Theme {
	th := MarkdownTheme()
	th.Text = s.Palette.TextMuted
	th.Muted = s.Palette.TextMuted
	return th
}

// CodeColors returns OpenCode's colors for the tokens of code: pink keywords, green strings, orange properties, purple types and teal constants.
func CodeColors() *markdown.CodeColors {
	cc := &markdown.CodeColors{Text: s.Palette.Text}
	tok := func(kind syntax.TokenKind, light, dark string) {
		cc.Tokens[kind].Color = s.LightDark(s.Hex(light), s.Hex(dark))
	}
	tok(syntax.TokenKeyword, "#c83d8b", "#f799c6")
	tok(syntax.TokenOperator, "#c83d8b", "#f799c6")
	tok(syntax.TokenTag, "#c83d8b", "#f799c6")
	tok(syntax.TokenHeading, "#c83d8b", "#f799c6")
	tok(syntax.TokenType, "#5230c2", "#9e99f7")
	tok(syntax.TokenFunction, "#2c47c8", "#a2bcff")
	tok(syntax.TokenLink, "#2c47c8", "#a2bcff")
	tok(syntax.TokenProperty, "#d16427", "#ff9ae2")
	tok(syntax.TokenAttribute, "#d16427", "#ff9ae2")
	tok(syntax.TokenConstant, "#007b80", "#93e9f6")
	tok(syntax.TokenNumber, "#007b80", "#93e9f6")
	tok(syntax.TokenEscape, "#007b80", "#93e9f6")
	tok(syntax.TokenString, "#198b43", "#00ceb9")
	tok(syntax.TokenRegexp, "#198b43", "#00ceb9")
	tok(syntax.TokenComment, "#5c5c5c", "#aeaeae")
	tok(syntax.TokenMeta, "#5c5c5c", "#aeaeae")
	tok(syntax.TokenInserted, "#198b43", "#6bd586")
	tok(syntax.TokenDeleted, "#b82d35", "#f17471")
	tok(syntax.TokenInvalid, "#b82d35", "#f17471")
	cc.Tokens[syntax.TokenHeading].Bold = true
	cc.Tokens[syntax.TokenStrong].Bold = true
	cc.Tokens[syntax.TokenEmphasis].Italic = true
	return cc
}
