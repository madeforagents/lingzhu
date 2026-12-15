package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MCPEntry is one row of the MCP server list.
type MCPEntry struct {
	Name      string
	Status    string
	Tools     int
	Connected bool
}

// MCPForm is the editable values of the selected server.
type MCPForm struct {
	Name    *ui.Signal[string]
	Command *ui.Signal[string]
	Args    *ui.Signal[string]
	Env     *ui.Signal[string]
	URL     *ui.Signal[string]
	Headers *ui.Signal[string]
	Enabled *ui.Signal[bool]
}

// MCPSettingsProps is the MCP settings dialog's state, data and actions.
type MCPSettingsProps struct {
	Rev        *ui.Signal[uint64]
	Open       *ui.Signal[bool]
	Text       locales.Messages
	Entries    func() []MCPEntry
	SelectedID func() string
	Form       MCPForm
	Error      func() string
	OnSelect   func(string)
	OnAdd      func()
	OnSave     func()
	OnDelete   func()
}

// MCPSettingsDialog draws the MCP server settings over the window while open.
func MCPSettingsDialog(props MCPSettingsProps) {
	ui.Dialog(props.Open, func(panel ui.Element) {
		components.Dialog(panel, 680, true)
		panel.Style(s.Height(520))
		ui.Dynamic(func() {
			props.Rev.Get()
			components.DialogHeader(props.Text.McpServers(), props.Text.Close(), func() {
				props.Open.Set(false)
			})
			ui.Row().Style(s.Grow(1), s.Gap(16), s.Align(s.Stretch)).Children(func() {
				mcpList(props)
				ui.ScrollView().Style(s.Grow(1), s.PaddingEnd(18)).Children(func() {
					mcpDetail(props)
				})
			})
			if message := props.Error(); message != "" {
				ui.Text(message).Style(s.FontSize(13), s.TextColor(s.Palette.Danger), s.LineHeight(1.5))
			}
		})
	})
}

// mcpList draws the servers beside their details.
func mcpList(props MCPSettingsProps) {
	ui.Column().Style(s.Width(190)).Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.For(props.Entries, func(entry MCPEntry) string { return entry.Name }, func(entry MCPEntry) {
				mcpRow(props, entry)
			})
			ui.Row().Style(s.Margin(6, 0, 0, 0)).Children(func() {
				components.NeutralButton(props.Text.McpAddServer(), func() {
					if props.OnAdd != nil {
						props.OnAdd()
					}
				})
			})
		})
	})
}

// mcpRow draws one server in the list.
func mcpRow(props MCPSettingsProps, entry MCPEntry) {
	row := ui.ButtonBase().
		Style(
			s.Width(s.Fill), s.Height(30), s.Padding(0, 8), s.Gap(8), s.Radius(6),
			s.Hover(s.Background(components.OverlayHover())),
			s.Dynamic(func() s.Attr {
				if entry.Name == props.SelectedID() {
					return s.Background(components.OverlayPressed())
				}
				return s.Attr{}
			}),
		).
		Label(entry.Name)
	row.OnClick(func() {
		if props.OnSelect != nil {
			props.OnSelect(entry.Name)
		}
	})
	row.Children(func() {
		dot := s.Palette.Text.Alpha(0.25)
		if entry.Connected {
			dot = s.Palette.Success
		}
		ui.Box().Style(s.Width(6), s.Height(6), s.Background(dot), s.Radius(3)).AccessHidden(true)
		ui.Text(entry.Name).Style(s.FontSize(13), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Grow(1))
	})
}

// mcpDetail draws the selected server's form.
func mcpDetail(props MCPSettingsProps) {
	f := props.Form
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Text(props.Text.McpServers()).Style(s.FontSize(15), s.FontWeight(530))
		ui.Text(props.Text.McpHint()).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
		ui.Field(props.Text.McpName(), func() {
			components.QuietTextInput(f.Name).Placeholder("").Style(s.Width(s.Fill))
		})
		ui.Field(props.Text.McpURL(), func() {
			components.QuietTextInput(f.URL).Placeholder("https://example.com/mcp").Style(s.Width(s.Fill))
		}).Description(props.Text.McpURLHint())
		ui.Field(props.Text.McpCommand(), func() {
			components.QuietTextInput(f.Command).Placeholder("npx").Style(s.Width(s.Fill))
		})
		ui.Field(props.Text.McpArgs(), func() {
			components.QuietTextInput(f.Args).Placeholder("-y @modelcontextprotocol/server-filesystem").Style(s.Width(s.Fill))
		})
		ui.Field(props.Text.McpEnv(), func() {
			in := ui.TextAreaBase(f.Env).Lines(3, 6)
			in.Style(s.Width(s.Fill), s.Padding(9), s.Radius(6), s.Background(components.PanelColor()), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Font("monospace"), s.FontSize(12))
			in.FocusRing(false)
		}).Description(props.Text.McpEnvHint())
		ui.Field(props.Text.McpHeaders(), func() {
			in := ui.TextAreaBase(f.Headers).Lines(2, 5)
			in.Style(s.Width(s.Fill), s.Padding(9), s.Radius(6), s.Background(components.PanelColor()), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Font("monospace"), s.FontSize(12))
			in.FocusRing(false)
		}).Description(props.Text.McpHeadersHint())
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Switch(f.Enabled, props.Text.McpEnabled())
			ui.Text(props.Text.McpEnabled()).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			components.NeutralButton(props.Text.McpDelete(), func() {
				if props.OnDelete != nil {
					props.OnDelete()
				}
			})
			ui.Spacer()
			components.ContrastButton(props.Text.McpSave(), func() {
				if props.OnSave != nil {
					props.OnSave()
				}
			})
		})
		for _, entry := range props.Entries() {
			if entry.Name == props.SelectedID() {
				line := entry.Status
				if entry.Tools > 0 {
					line += " · " + props.Text.McpToolsCount(entry.Tools)
				}
				ui.Text(line).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
				break
			}
		}
	})
}
