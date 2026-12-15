package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SavedRuleEntry is one remembered approval as the preferences dialog lists it.
type SavedRuleEntry struct {
	Action   string
	Resource string
}

// PreferencesProps is the preferences dialog's state and actions.
type PreferencesProps struct {
	Open                 *ui.Signal[bool]
	Text                 locales.Messages
	Language             *ui.Signal[string]
	Timeline             *ui.Signal[string]
	Notifications        *ui.Signal[bool]
	NotificationsBlocked *ui.Signal[bool]
	Grouped              string
	Separate             string
	OnLanguage           func(string)
	OnTimeline           func(string)
	OnNotifications      func(bool)
	OnClose              func()
	// Rev wakes the rules list; Rules lists remembered approvals and OnDeleteRule forgets one.
	Rev          *ui.Signal[uint64]
	Rules        func() []SavedRuleEntry
	OnDeleteRule func(action, resource string)
	// Search chooses the web search provider (auto, exa, tavily); SearchKey is its API key, shown for the API choices.
	Search    *ui.Signal[string]
	SearchKey *ui.Signal[string]
}

// savedRules draws the remembered approvals with a way to forget each.
func savedRules(props PreferencesProps) {
	ui.Field(props.Text.PermissionRules(), func() {
		ui.Dynamic(func() {
			if props.Rev != nil {
				props.Rev.Get()
			}
			rules := props.Rules()
			if len(rules) == 0 {
				ui.Text(props.Text.PermissionRulesEmpty()).
					Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
				return
			}
			ui.Column().Style(s.Gap(4)).Children(func() {
				for _, rule := range rules {
					action, resource := rule.Action, rule.Resource
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(action).Style(s.FontSize(13), s.FontWeight(440), s.NoShrink(true))
						ui.Text(resource).Style(s.Font("monospace"), s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
						components.IconButton(components.IconButtonProps{
							Icon:  "x",
							Label: props.Text.QueueRemove(),
							Size:  20,
							OnClick: func() {
								if props.OnDeleteRule != nil {
									props.OnDeleteRule(action, resource)
								}
							},
						})
					})
				}
			})
		})
	})
}

// PreferencesDialog draws the app's preferences over the window while open.
func PreferencesDialog(props PreferencesProps) {
	ui.Watch(props.Language.Get, func(value, prev string) {
		if prev != "" && value != prev && props.OnLanguage != nil {
			props.OnLanguage(value)
		}
	})
	ui.Watch(props.Timeline.Get, func(value, prev string) {
		if prev != "" && value != prev && props.OnTimeline != nil {
			props.OnTimeline(value)
		}
	})
	ui.Dialog(props.Open, func(panel ui.Element) {
		components.Dialog(panel, 480, false)
		close := func() {
			props.Open.Set(false)
			if props.OnClose != nil {
				props.OnClose()
			}
		}
		components.DialogHeader(props.Text.Preferences(), props.Text.Close(), close)
		ui.Text(props.Text.PreferencesLanguageHint()).
			Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
		ui.Field(props.Text.PreferencesLanguage(), func() {
			ui.RadioGroup(func() {
				ui.Radio(props.Language, "zh-Hans", props.Text.LanguageChinese())
				ui.Radio(props.Language, "en", props.Text.LanguageEnglish())
			}).Style(s.Direction(s.Horizontal), s.Gap(16))
		})
		ui.Field(props.Text.PreferencesTimeline(), func() {
			ui.RadioGroup(func() {
				ui.Radio(props.Timeline, props.Grouped, props.Text.TimelineGrouped())
				ui.Radio(props.Timeline, props.Separate, props.Text.TimelineSeparate())
			}).Style(s.Direction(s.Horizontal), s.Gap(16))
		})
		ui.Text(props.Text.PreferencesTimelineHint()).
			Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
		if props.Notifications != nil {
			ui.Field(props.Text.PreferencesNotifications(), func() {
				ui.Switch(props.Notifications, props.Text.PreferencesNotificationsEnabled()).
					OnChange(func() {
						if props.OnNotifications != nil {
							props.OnNotifications(props.Notifications.Peek())
						}
					})
			})
			ui.Text(props.Text.PreferencesNotificationsHint()).
				Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
			ui.Show(
				func() bool {
					return props.NotificationsBlocked != nil && props.NotificationsBlocked.Get() && props.Notifications.Get()
				},
				func() {
					ui.Text(props.Text.NotificationsBlockedHint()).
						Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.LineHeight(1.5))
				},
			)
		}
		if props.Rules != nil {
			savedRules(props)
		}
		if props.Search != nil {
			ui.Field(props.Text.WebSearch(), func() {
				ui.RadioGroup(func() {
					ui.Radio(props.Search, "auto", props.Text.WebSearchAuto())
					ui.Radio(props.Search, "exa", "Exa")
					ui.Radio(props.Search, "tavily", "Tavily")
				}).Style(s.Direction(s.Horizontal), s.Gap(16))
			})
			ui.Show(
				func() bool { return props.Search.Get() != "" && props.Search.Get() != "auto" },
				func() {
					ui.Field(props.Text.ApiKey(), func() {
						in := components.QuietTextInput(props.SearchKey).Placeholder("")
						in.Password(true)
						in.Style(s.Width(s.Fill))
					})
				},
			)
		}
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			components.ContrastButton(props.Text.Close(), close)
		})
	})
}
