// Package embedv2 rewrites the bot's embed messages into Components V2
// container messages. Discord renders a container like an embed (accent
// stripe, title, text, image, footer), but it also takes the message's
// buttons inside the same card instead of floating below it.
//
// Discord forbids mixing the IS_COMPONENTS_V2 flag with content or embeds,
// and once a message carries the flag it keeps it for life. So every payload
// that sets embeds must go through Apply or ApplyUpdate: legacy messages
// convert on the next edit, and an already-V2 message would reject the edit
// otherwise.
package embedv2

import (
	"strings"
	"unicode/utf8"

	"github.com/disgoorg/disgo/discord"
)

const (
	// maxComponents is Discord's per-message cap on total components, every
	// nested one included.
	maxComponents = 40
	// maxText is Discord's per-message cap on characters across every text
	// display of a V2 message.
	maxText = 4000
	// placeholder is a zero width space: the one character a container with
	// nothing else in it needs to stay valid.
	placeholder = "​"
)

// Apply rewrites a MessageCreate mixing embeds and components into a V2
// message: one container per embed with the buttons folded into the last
// one. Without both there is nothing to merge, and the message goes out as
// it is: an embed alone renders fine and has no buttons to house.
func Apply(msg discord.MessageCreate) discord.MessageCreate {
	if len(msg.Embeds) == 0 || len(msg.Components) == 0 {
		return msg
	}
	tree := layout(msg.Content, msg.Embeds, msg.Components)
	if tree == nil {
		return msg
	}
	msg.Content = ""
	msg.Embeds = nil
	msg.Components = tree
	msg.Flags = msg.Flags.Add(discord.MessageFlagIsComponentsV2)
	return msg
}

// ApplyUpdate is Apply for an edit. An edit only sets the fields it is
// given, so the rules differ a little from a create:
//
//   - Embeds absent: nothing to convert, the edit goes out as it is.
//   - Components set to rows: they fold into the last container. So does
//     any other container child passed there, like a collapsible.
//   - Components set to an empty slice, the bot's "clear the buttons"
//     idiom: the containers go out without rows, which clears the buttons
//     while keeping the card a V2 message needs.
//   - Components nil: the containers go out without rows. A V2 edit replaces
//     the whole component tree, so a caller keeping the old buttons must
//     pass them again.
func ApplyUpdate(msg discord.MessageUpdate) discord.MessageUpdate {
	if msg.Embeds == nil || len(*msg.Embeds) == 0 {
		return msg
	}
	var rows []discord.LayoutComponent
	if msg.Components != nil {
		rows = *msg.Components
	}
	var content string
	if msg.Content != nil {
		content = *msg.Content
	}
	tree := layout(content, *msg.Embeds, rows)
	if tree == nil {
		return msg
	}
	flags := discord.MessageFlagIsComponentsV2
	if msg.Flags != nil {
		flags = msg.Flags.Add(discord.MessageFlagIsComponentsV2)
	}
	msg.Content = nil
	msg.Embeds = nil
	msg.Components = &tree
	msg.Flags = &flags
	return msg
}

// layout lays a message's content, embeds and rows out as V2 components: a
// text display for the content, one container per embed with the rows folded
// into the last. Rows may be empty while non-nil, the clear-the-buttons
// idiom. It returns nil when the layout cannot fit Discord's V2 limits,
// leaving the caller's message as it was.
func layout(content string, embeds []discord.Embed, rows []discord.LayoutComponent) []discord.LayoutComponent {
	var tree []discord.LayoutComponent
	if content != "" {
		tree = append(tree, discord.NewTextDisplay(content))
	}

	containers := make([]discord.ContainerComponent, 0, len(embeds))
	for _, embed := range embeds {
		containers = append(containers, embedContainer(embed))
	}
	if len(containers) > 0 {
		last := len(containers) - 1
		for _, row := range rows {
			if sub, ok := row.(discord.ContainerSubComponent); ok {
				containers[last] = containers[last].AddComponents(sub)
			}
		}
	}
	for _, container := range containers {
		tree = append(tree, container)
	}
	// Rows without an embed to ride in keep their legacy place below the
	// rest; the guarded callers never produce this, but stay correct.
	if len(containers) == 0 {
		tree = append(tree, rows...)
	}

	if countComponents(tree) > maxComponents {
		return nil
	}
	fitText(tree)
	return tree
}

// embedContainer lays an embed out as a container, in the order an embed
// renders its parts: author, title and description (the thumbnail riding as
// a section accessory), the fields, the image, then a separator and the
// footer with the timestamp.
func embedContainer(embed discord.Embed) discord.ContainerComponent {
	var parts []discord.ContainerSubComponent

	if embed.Author != nil && embed.Author.Name != "" {
		parts = append(parts, discord.NewTextDisplay(subtext(authorText(embed.Author))))
	}

	// Title and description share a section so the thumbnail can sit beside
	// the header, the way an embed draws its corner thumbnail.
	var head []discord.TextDisplayComponent
	if embed.Title != "" {
		head = append(head, discord.NewTextDisplay(headerText(embed.Title, embed.URL)))
	}
	if embed.Description != "" {
		head = append(head, discord.NewTextDisplay(embed.Description))
	}
	thumbnailURL := ""
	if embed.Thumbnail != nil {
		thumbnailURL = embed.Thumbnail.URL
	}
	switch {
	case thumbnailURL != "" && len(head) > 0:
		section := discord.NewSection(sectionSubs(head)...).WithAccessory(discord.NewThumbnail(thumbnailURL))
		parts = append(parts, section)
	case thumbnailURL != "":
		// A thumbnail without text cannot be a section accessory; show it
		// as the image it is.
		parts = append(parts, galleryItem(thumbnailURL))
	default:
		for _, display := range head {
			parts = append(parts, display)
		}
	}

	parts = append(parts, fieldDisplays(embed.Fields)...)

	if embed.Image != nil {
		parts = append(parts, galleryItem(embed.Image.URL))
	}

	footer := ""
	if embed.Footer != nil {
		footer = embed.Footer.Text
	}
	if embed.Timestamp != nil {
		ts := discord.NewTimestamp(discord.TimestampStyleShortDateTime, *embed.Timestamp).Format()
		if footer != "" {
			footer += " · "
		}
		footer += ts
	}
	if footer != "" {
		parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(subtext(footer)))
	}

	if len(parts) == 0 {
		parts = append(parts, discord.NewTextDisplay(placeholder))
	}
	container := discord.NewContainer()
	if embed.Color != 0 {
		container = container.WithAccentColor(embed.Color)
	}
	return container.WithComponents(parts...)
}

// sectionSubs lifts text displays into the interface a section takes. A
// slice cannot convert on its own: Go only converts per element.
func sectionSubs(displays []discord.TextDisplayComponent) []discord.SectionSubComponent {
	subs := make([]discord.SectionSubComponent, len(displays))
	for i, display := range displays {
		subs[i] = display
	}
	return subs
}

// headerText renders an embed title as the header markdown a text display
// shows, keeping the title's link when the embed has one.
func headerText(title, url string) string {
	if url == "" {
		return "## " + title
	}
	return "## [" + title + "](" + url + ")"
}

// authorText renders an embed author, keeping the author's link. An author
// icon has no text display equivalent and is dropped.
func authorText(author *discord.EmbedAuthor) string {
	if author.URL == "" {
		return author.Name
	}
	return "[" + author.Name + "](" + author.URL + ")"
}

// subtext marks a line as the small gray text Discord draws apart from the
// content: the embed author above and the footer below.
func subtext(text string) string {
	return "-# " + text
}

// galleryItem is a one image media gallery, how an embed's image shows in
// V2. The URL may be a plain URL or an attachment:// reference to a file on
// the same message, both unfurl the same.
func galleryItem(url string) discord.ContainerSubComponent {
	return discord.NewMediaGallery(discord.MediaGalleryItem{Media: discord.UnfurledMediaItem{URL: url}})
}

// fieldDisplays renders an embed's fields as text displays. Embeds draw
// consecutive inline fields side by side, which V2 text cannot; a run of
// them shares one display, one field per line, so the group stays compact.
func fieldDisplays(fields []discord.EmbedField) []discord.ContainerSubComponent {
	var displays []discord.ContainerSubComponent
	var inlineRun []string
	flush := func() {
		if len(inlineRun) > 0 {
			displays = append(displays, discord.NewTextDisplay(strings.Join(inlineRun, "\n")))
			inlineRun = nil
		}
	}
	for _, field := range fields {
		if field.Inline != nil && *field.Inline {
			inlineRun = append(inlineRun, fieldName(field)+" "+field.Value)
			continue
		}
		flush()
		displays = append(displays, discord.NewTextDisplay(fieldName(field)+"\n"+field.Value))
	}
	flush()
	return displays
}

// fieldName renders a field's name the way an embed draws it: semibold.
// Names already carrying their own markdown, as several of the bot's do,
// keep it.
func fieldName(field discord.EmbedField) string {
	if strings.Contains(field.Name, "**") {
		return field.Name
	}
	return "**" + field.Name + "**"
}

// fitText trims the tree's text displays down to Discord's V2 character cap.
// Each pass shortens the largest display by the overflow, so the footer and
// the buttons under the text survive a long description.
func fitText(tree []discord.LayoutComponent) {
	for range maxComponents {
		total := totalText(tree)
		if total <= maxText {
			return
		}
		overflow := total - maxText
		size := 0
		walkText(tree, func(content string) (string, bool) {
			if n := utf8.RuneCountInString(content); n > size {
				size = n
			}
			return content, false
		})
		if size == 0 {
			return
		}
		keep := size - overflow - 1
		if keep < 0 {
			keep = 0
		}
		done := false
		walkText(tree, func(content string) (string, bool) {
			if done || utf8.RuneCountInString(content) != size {
				return content, false
			}
			done = true
			return truncate(content, keep) + "…", true
		})
	}
}

// truncate cuts a string to at most max runes, on rune boundaries.
func truncate(text string, max int) string {
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	return string([]rune(text)[:max])
}

// walkText visits every text display in the tree, those inside sections and
// collapsibles included. A visitor rewrites a display by returning its new
// content with true; the walk splices the change back into the tree.
func walkText(tree []discord.LayoutComponent, visit func(content string) (string, bool)) {
	for i, component := range tree {
		tree[i] = rewriteText(component, visit).(discord.LayoutComponent)
	}
}

// rewriteText runs the visitor over one component and everything nested in
// it, returning the component with the changes spliced in. It hands back the
// same concrete type it was given, so callers can assert it back into the
// slot it came from.
func rewriteText(component discord.Component, visit func(content string) (string, bool)) discord.Component {
	switch c := component.(type) {
	case discord.TextDisplayComponent:
		if content, changed := visit(c.Content); changed {
			return c.WithContent(content)
		}
	case discord.ContainerComponent:
		for j, sub := range c.Components {
			c.Components[j] = rewriteText(sub, visit).(discord.ContainerSubComponent)
		}
		return c
	case discord.SectionComponent:
		for k, part := range c.Components {
			c.Components[k] = rewriteText(part, visit).(discord.SectionSubComponent)
		}
		return c
	case discord.CollapsibleComponent:
		for i := range c.Items {
			for j, sub := range c.Items[i].Components {
				c.Items[i].Components[j] = rewriteText(sub, visit).(discord.CollapsibleSubComponent)
			}
		}
		return c
	}
	return component
}

// totalText counts the characters across every text display in the tree.
func totalText(tree []discord.LayoutComponent) int {
	total := 0
	walkText(tree, func(content string) (string, bool) {
		total += utf8.RuneCountInString(content)
		return content, false
	})
	return total
}

// countComponents counts every component in the tree, nested ones included,
// the way Discord caps a V2 message at 40.
func countComponents(tree []discord.LayoutComponent) int {
	count := 0
	for _, component := range tree {
		count += countComponent(component)
	}
	return count
}

// countComponent counts one component and everything nested in it: a
// section's accessory, a row's buttons, an overflow menu's items and a
// collapsible's contents all count toward the cap.
func countComponent(component discord.Component) int {
	n := 1
	switch c := component.(type) {
	case discord.ContainerComponent:
		for _, sub := range c.Components {
			n += countComponent(sub)
		}
	case discord.SectionComponent:
		for _, part := range c.Components {
			n += countComponent(part)
		}
		if c.Accessory != nil {
			n += countComponent(c.Accessory)
		}
	case discord.ActionRowComponent:
		for _, sub := range c.Components {
			n += countComponent(sub)
		}
	case discord.OverflowMenuComponent:
		for _, group := range c.Groups {
			n += len(group.Components)
		}
	case discord.CollapsibleComponent:
		for _, item := range c.Items {
			for _, sub := range item.Components {
				n += countComponent(sub)
			}
		}
	}
	return n
}
