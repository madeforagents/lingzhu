package views

import (
	"fmt"

	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// ChatRow is a stable timeline row item whose handle survives live content changes.
type ChatRow struct {
	Row viewmodel.Row
	key any
}

// stableRowIdentity names a tool or activity row across shape changes.
func stableRowIdentity(row viewmodel.Row) string {
	return fmt.Sprintf("%d/%v/%v", row.Kind, row.Activity, row.Key)
}

// activityHasTools reports whether a row's parts include a tool call.
func activityHasTools(row viewmodel.Row) bool {
	for _, part := range row.Parts {
		if part.Part.Type == viewmodel.PartTool {
			return true
		}
	}
	return false
}

// rowValues unwraps list row handles into projection rows.
func rowValues(rows []*ChatRow) []viewmodel.Row {
	out := make([]viewmodel.Row, len(rows))
	for i, row := range rows {
		out[i] = row.Row
	}
	return out
}

// keyForRow keeps tool activity rows and tails stable and keys other rows by place and shape.
func keyForRow(row viewmodel.Row) any {
	if row.Kind == viewmodel.RowActivity && activityHasTools(row) {
		return stableRowIdentity(row)
	}
	if row.Kind == viewmodel.RowTail {
		return stableRowIdentity(row)
	}
	return rowKey(row)
}

// findRow returns the live row with the given stable identity, reading rev first.
func findRow(host ChatHost, convID uint64, rev *ui.Signal[uint64], identity string) (viewmodel.Row, bool) {
	rev.Get()
	for _, row := range host.Rows(convID) {
		if fmt.Sprint(keyForRow(row)) == identity {
			return row, true
		}
	}
	return viewmodel.Row{}, false
}
