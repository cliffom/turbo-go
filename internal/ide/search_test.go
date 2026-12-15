package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestSearchChangeCounts(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	one, two := newDocument("one", ""), newDocument("two", "")
	a.add(one)
	a.add(two)
	one.Insert("count Count item_count counter")
	two.Insert("COUNT")
	replace := func() {
		press(a, tcell.KeyF30, tcell.KeyTab, tcell.KeyF2, tcell.KeyF3)
		typeText(a, "count")
		press(a, tcell.KeyEnter)
		typeText(a, "count")
		press(a, tcell.KeyCtrlA)
	}
	replace()
	if !strings.Contains(screenText(a), "2 replacements in 2 files") {
		t.Fatal(screenText(a))
	}
	two.Insert("!")
	press(a, tcell.KeyEnter)
	if one.Text() != "count Count item_count counter" || two.Text() != "COUNT!" {
		t.Fatal("applied stale preview")
	}
	replace()
	press(a, tcell.KeyEnter)
	if one.Text() != "count count item_count counter" || two.Text() != "count!" {
		t.Fatal(one.Text(), two.Text())
	}
	one.Undo()
	two.Undo()
	if one.Text() != "count Count item_count counter" || two.Text() != "COUNT!" {
		t.Fatal("wrong history")
	}
}
