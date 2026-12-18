package app

// preferenceState holds persistent view and behavior preferences.
type preferenceState struct {
	// timelineStyle chooses how the timeline groups tool calls.
	timelineStyle string
	// timelinePlaces remembers each conversation's first visible row key, with pendingPlace writes debounced.
	timelinePlaces map[uint64]string
	placeSaves     map[uint64]*placeSave
	// themeVariant names the appearance theme; empty is the default warm theme.
	themeVariant string
	// searchProviderName chooses web search: auto, exa or tavily.
	searchProviderName string
	// notifications says whether desktop notifications may show.
	notifications bool
	// notificationsBlocked says the system refused notifications, so the preferences can explain it.
	notificationsBlocked bool
}

// newPreferenceState makes default preferences.
func newPreferenceState() preferenceState {
	return preferenceState{
		timelineStyle:  timelineGrouped,
		timelinePlaces: map[uint64]string{},
		placeSaves:     map[uint64]*placeSave{},
		notifications:  true,
	}
}
