package viewmodel

import "strings"

// FindMatch is one occurrence in the timeline's visible prose.
type FindMatch struct {
	Row        int
	Occurrence int
}

// FindMatches lists the occurrences of query in user and assistant prose rows, in timeline order.
func FindMatches(rows []Row, query string) []FindMatch {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}
	var matches []FindMatch
	for i := range rows {
		text := rowFindText(rows[i])
		if text == "" {
			continue
		}
		count := strings.Count(strings.ToLower(text), query)
		for occurrence := range count {
			matches = append(matches, FindMatch{Row: i, Occurrence: occurrence})
		}
	}
	return matches
}

// rowFindText returns the searchable prose of a row, or empty when the row does not hold any.
func rowFindText(row Row) string {
	switch row.Kind {
	case RowMessage:
		if row.Message != nil && (row.Message.Role == RoleUser || row.Message.Role == RoleAssistant) {
			return row.Message.Text
		}
	case RowText:
		if len(row.Parts) > 0 && row.Parts[0].Part != nil {
			return row.Parts[0].Part.Text
		}
	}
	return ""
}
