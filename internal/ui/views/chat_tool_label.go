package views

import (
	"strconv"

	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	labelFont    = s.Of(s.FontSize(13), s.FontWeight(440))
	labelNumFont = s.Of(s.FontSize(13), s.FontWeight(440), s.FontFeatures("\"tnum\""))
)

// labelTextWidth measures one run of a group label in the label's type.
func labelTextWidth(value string, font s.Attr) float32 {
	if value == "" {
		return 0
	}
	return ui.ShapeText(value, font, 0).Width
}

// labelClauseWidth measures one count or name clause.
func labelClauseWidth(clause viewmodel.LabelClause) float32 {
	if clause.Count > 0 {
		return labelTextWidth(strconv.Itoa(clause.Count), labelNumFont) + 4 + labelTextWidth(clause.Noun, labelFont)
	}
	return labelTextWidth(clause.Text, labelFont)
}

// labelCarWidth measures a car's verb, comma spacing and clauses.
func labelCarWidth(car viewmodel.LabelCar) float32 {
	var width float32
	if car.Verb != "" {
		width += labelTextWidth(car.Verb+" ", labelFont)
		if len(car.Clauses) > 0 {
			width += 4
		}
	}
	for i, clause := range car.Clauses {
		if i > 0 {
			width += labelTextWidth(", ", labelFont)
		}
		width += labelClauseWidth(clause)
	}
	return width
}

// fitLabel trims clauses and cars that exceed available width, counting them in More.
func fitLabel(model viewmodel.LabelModel, avail float32) viewmodel.LabelModel {
	if len(model.Cars) == 0 || avail <= 0 {
		return model
	}
	dotWidth := 8 + labelTextWidth("·", labelFont)
	commaWidth := labelTextWidth(", ", labelFont)
	units := 0
	var full float32
	for i, car := range model.Cars {
		if i > 0 {
			full += dotWidth
		}
		full += labelCarWidth(car)
		if len(car.Clauses) == 0 {
			units++
		} else {
			units += len(car.Clauses)
		}
	}
	if full <= avail+0.5 {
		return model
	}
	baseWidth := func(car viewmodel.LabelCar, first bool) float32 {
		var width float32
		if !first {
			width += dotWidth
		}
		if car.Verb != "" {
			width += labelTextWidth(car.Verb+" ", labelFont) + 4
		}
		return width
	}
	tailWidth := func(remaining int) float32 {
		if remaining <= 0 {
			return 0
		}
		return dotWidth + labelTextWidth("+"+strconv.Itoa(remaining), labelNumFont)
	}
	var kept []viewmodel.LabelCar
	var used float32
	keptAny := false
	remaining := units
	for _, car := range model.Cars {
		if remaining <= 0 {
			break
		}
		if len(car.Clauses) == 0 {
			width := baseWidth(car, len(kept) == 0)
			next := remaining - 1
			if keptAny && used+width+tailWidth(next) > avail {
				break
			}
			used += width
			remaining = next
			kept = append(kept, car)
			keptAny = true
			continue
		}
		carStart := baseWidth(car, len(kept) == 0)
		var clauses []viewmodel.LabelClause
		carUsed := used
		started := false
		for _, clause := range car.Clauses {
			width := labelClauseWidth(clause)
			if !started {
				width += carStart
			} else if len(clauses) > 0 {
				width += commaWidth
			}
			next := remaining - 1
			if keptAny && carUsed+width+tailWidth(next) > avail {
				break
			}
			carUsed += width
			remaining = next
			clauses = append(clauses, clause)
			started = true
			keptAny = true
		}
		if len(clauses) > 0 {
			fitted := car
			fitted.Clauses = clauses
			kept = append(kept, fitted)
			used = carUsed
		}
		if len(clauses) < len(car.Clauses) {
			break
		}
	}
	if remaining <= 0 {
		return model
	}
	out := model
	out.Cars = kept
	out.More = remaining
	return out
}

// labelModelEqual compares two fitted labels so memoized bindings only change when their display does.
func labelModelEqual(a, b viewmodel.LabelModel) bool {
	if a.Text != b.Text || a.More != b.More || len(a.Cars) != len(b.Cars) {
		return false
	}
	for i := range a.Cars {
		ca, cb := a.Cars[i], b.Cars[i]
		if ca.ID != cb.ID || ca.Verb != cb.Verb || len(ca.Clauses) != len(cb.Clauses) {
			return false
		}
		for j := range ca.Clauses {
			if ca.Clauses[j] != cb.Clauses[j] {
				return false
			}
		}
	}
	return true
}

// labelClauseIndex finds a clause's position in a car.
func labelClauseIndex(car viewmodel.LabelCar, id string) int {
	for i, clause := range car.Clauses {
		if clause.ID == id {
			return i
		}
	}
	return -1
}
