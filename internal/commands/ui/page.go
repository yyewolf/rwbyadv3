package ui

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
)

// The pagination buttons' actions, the last segment of their custom ids.
const (
	ActionPrev    = "prev"
	ActionRefresh = "refresh"
	ActionNext    = "next"
)

// PerPage is how many entries a listing shows per page.
const PerPage = 10

// Page is one page of a listing of Count entries: Index is 0-based, Last is
// the last page's index (0 for an empty listing), and entries [Lo, Hi) are
// the ones it shows.
type Page struct {
	Index, Last int
	Lo, Hi      int
	Count       int
}

// Paginate picks the page index of a listing of count entries. It wraps
// around: before the first page is the last one, past the last the first.
func Paginate(count, index int) Page {
	last := 0
	if count > 0 {
		last = (count - 1) / PerPage
	}

	if index < 0 {
		index = last
	}
	if index > last {
		index = 0
	}

	lo := index * PerPage
	hi := min(lo+PerPage, count)

	return Page{Index: index, Last: last, Lo: lo, Hi: hi, Count: count}
}

// Label is the page's position, e.g. "page 2/5".
func (p Page) Label() string {
	return fmt.Sprintf("page %d/%d", p.Index+1, p.Last+1)
}

// Turn applies a pagination button's action to a page index.
func Turn(index int, action string) int {
	switch action {
	case ActionNext:
		return index + 1
	case ActionPrev:
		return index - 1
	}
	return index
}

// PageButtons is the Prev / Refresh / Next row; id builds each button's
// custom id from its action.
func PageButtons(id func(action string) string) discord.LayoutComponent {
	return discord.NewActionRow(
		discord.NewSecondaryButton("◀️ Prev", id(ActionPrev)),
		discord.NewSecondaryButton("🔄 Refresh", id(ActionRefresh)),
		discord.NewSecondaryButton("▶️ Next", id(ActionNext)),
	)
}
