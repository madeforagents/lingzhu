package app

import "lingzhu/internal/assistant/pending"

// promptQueues holds the requests waiting for the user, one open at a time per kind.
type promptQueues struct {
	permission pending.Queue[permissionPrompt]
	question   pending.Queue[questionPrompt]
	secret     pending.Queue[secretPrompt]
}
