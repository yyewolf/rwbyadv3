package cards

import (
	"fmt"
	"sort"
	"strings"
)

// creditOrder lists the credit kinds the game knows, in the order the
// /info embed shows them. Any other kind still renders, after these,
// from its YAML name.
var creditOrder = []string{"author", "image_author"}

// creditLabels names a credit kind in the embed. Kinds missing here
// show as their YAML name with underscores spaced out.
var creditLabels = map[string]string{
	"author":       "Author",
	"image_author": "Image",
}

// CreditLines renders the card's credits as one "Label : names" line
// per kind, in a stable order. Empty values, which validation refuses,
// would render as nothing.
func (c *Card) CreditLines() []string {
	if len(c.Credits) == 0 {
		return nil
	}

	known := make([]string, 0, len(c.Credits))
	unknown := make([]string, 0, len(c.Credits))
	for kind := range c.Credits {
		if _, ok := creditLabels[kind]; ok {
			known = append(known, kind)
		} else {
			unknown = append(unknown, kind)
		}
	}
	sort.Strings(unknown)

	lines := make([]string, 0, len(c.Credits))
	for _, kind := range creditOrder {
		if value, ok := c.Credits[kind]; ok && value != "" {
			lines = append(lines, fmt.Sprintf("%s : %s", creditLabels[kind], value))
		}
	}
	for _, kind := range unknown {
		if value := c.Credits[kind]; value != "" {
			lines = append(lines, fmt.Sprintf("%s : %s", creditLabel(kind), value))
		}
	}
	return lines
}

// creditLabel names a credit kind the game has no fixed label for.
func creditLabel(kind string) string {
	words := strings.Fields(strings.ReplaceAll(kind, "_", " "))
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}
