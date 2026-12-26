package embedv2

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
)

// bodyOf marshals a value and hands back its JSON tree for inspection.
func bodyOf(t *testing.T, value any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return body
}

// subTypes lists the component types of a JSON component list.
func subTypes(t *testing.T, subs any) []float64 {
	t.Helper()
	list, ok := subs.([]any)
	if !ok {
		t.Fatalf("component list is %T, want []any", subs)
	}
	types := make([]float64, 0, len(list))
	for _, sub := range list {
		m, ok := sub.(map[string]any)
		if !ok {
			t.Fatalf("component is %T, want object", sub)
		}
		types = append(types, m["type"].(float64))
	}
	return types
}

// richEmbed is an embed using everything the bot puts on one.
func richEmbed() discord.Embed {
	when := time.Date(2026, 12, 20, 18, 30, 0, 0, time.UTC)
	inline := true
	return discord.Embed{
		Title:       "A card appeared",
		URL:         "https://example.com/card",
		Description: "It glows.",
		Color:       0x5865F2,
		Timestamp:   &when,
		Footer:      &discord.EmbedFooter{Text: "RWBY Adventures"},
		Author:      &discord.EmbedAuthor{Name: "The Bot", URL: "https://example.com"},
		Thumbnail:   &discord.EmbedResource{URL: "attachment://ch.png"},
		Image:       &discord.EmbedResource{URL: "https://example.com/full.png"},
		Fields: []discord.EmbedField{
			{Name: "Rarity", Value: "rare", Inline: &inline},
			{Name: "Level", Value: "12", Inline: &inline},
			{Name: "**Stats :**", Value: "Health : 100"},
		},
	}
}

func withRow(msg discord.MessageCreate) discord.MessageCreate {
	return msg.AddComponents(discord.NewActionRow(discord.NewPrimaryButton("Go", "/go")))
}

func TestApplyConvertsRichEmbed(t *testing.T) {
	msg := Apply(withRow(discord.NewMessageCreate().WithContent("look").AddEmbeds(richEmbed())))

	body := bodyOf(t, msg)
	if content, ok := body["content"]; ok && content != "" {
		t.Errorf("content = %v, want absent: V2 messages cannot carry it", content)
	}
	if _, ok := body["embeds"]; ok {
		t.Errorf("embeds = %v, want gone: V2 messages cannot carry them", body["embeds"])
	}
	flags := body["flags"].(float64)
	if int(flags)&int(discord.MessageFlagIsComponentsV2) == 0 {
		t.Errorf("flags = %v, want the IS_COMPONENTS_V2 bit", flags)
	}

	// The message content leads as its own text display, the card follows.
	components := body["components"].([]any)
	if len(components) != 2 {
		t.Fatalf("components = %d entries, want the content text and the container", len(components))
	}
	if components[0].(map[string]any)["type"].(float64) != 10 {
		t.Errorf("first component = %v, want a text display (10)", components[0])
	}
	container := components[1].(map[string]any)
	if container["type"].(float64) != 17 {
		t.Errorf("type = %v, want 17 (container)", container["type"])
	}
	if container["accent_color"].(float64) != 0x5865F2 {
		t.Errorf("accent_color = %v, want the embed color", container["accent_color"])
	}

	// Author, header section with thumbnail, merged inline fields, stacked
	// field, image gallery, separator, footer, buttons folded in.
	want := []float64{10, 9, 10, 10, 12, 14, 10, 1}
	got := subTypes(t, container["components"])
	if len(got) != len(want) {
		t.Fatalf("container parts = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("container parts = %v, want %v", got, want)
		}
	}

	section := container["components"].([]any)[1].(map[string]any)
	accessory, ok := section["accessory"].(map[string]any)
	if !ok || accessory["type"].(float64) != 11 {
		t.Errorf("section accessory = %v, want a thumbnail (11)", section["accessory"])
	}

	row := container["components"].([]any)[7].(map[string]any)
	buttons := row["components"].([]any)
	if len(buttons) != 1 || buttons[0].(map[string]any)["custom_id"] != "/go" {
		t.Errorf("row buttons = %v, want the original button", buttons)
	}

	footer := container["components"].([]any)[6].(map[string]any)
	content := footer["content"].(string)
	if content != "-# RWBY Adventures · <t:1797791400:f>" {
		t.Errorf("footer = %q, want the subtext footer with its timestamp", content)
	}

	merged := container["components"].([]any)[2].(map[string]any)
	if merged["content"].(string) != "**Rarity** rare\n**Level** 12" {
		t.Errorf("inline run = %q, want both fields on their own line", merged["content"])
	}
}

func TestApplyKeepsPlainFieldNamesBold(t *testing.T) {
	embed := discord.Embed{Title: "T", Fields: []discord.EmbedField{{Name: "**Buff :**", Value: "Rarity"}}}
	msg := Apply(discord.NewMessageCreate().AddEmbeds(embed).AddComponents(discord.NewActionRow()))

	container := bodyOf(t, msg)["components"].([]any)[0].(map[string]any)
	// The title text display leads, the field follows it.
	field := container["components"].([]any)[1].(map[string]any)
	if field["content"].(string) != "**Buff :**\nRarity" {
		t.Errorf("field = %q, want the name kept as written", field["content"])
	}
}

func TestApplyWithoutBothPartsIsUntouched(t *testing.T) {
	embedOnly := discord.NewMessageCreate().AddEmbeds(richEmbed())
	if got := Apply(embedOnly); len(got.Components) != 0 || got.Flags&discord.MessageFlagIsComponentsV2 != 0 {
		t.Errorf("embed without components must stay an embed, got %+v", got)
	}

	rowsOnly := discord.NewMessageCreate().WithContent("hi").AddComponents(discord.NewActionRow())
	if got := Apply(rowsOnly); len(got.Embeds) != 0 || got.Flags&discord.MessageFlagIsComponentsV2 != 0 {
		t.Errorf("components without embeds must stay legacy, got %+v", got)
	}
}

func TestApplyUpdateClearsButtons(t *testing.T) {
	// The empty slice is the bot's "clear the buttons" idiom: the container
	// stays, the rows go.
	msg := ApplyUpdate(discord.NewMessageUpdate().WithEmbeds(richEmbed()).WithComponents([]discord.LayoutComponent{}...))

	body := bodyOf(t, msg)
	if int(body["flags"].(float64))&int(discord.MessageFlagIsComponentsV2) == 0 {
		t.Errorf("flags = %v, want IS_COMPONENTS_V2", body["flags"])
	}
	container := body["components"].([]any)[0].(map[string]any)
	for _, sub := range container["components"].([]any) {
		if sub.(map[string]any)["type"].(float64) == 1 {
			t.Errorf("container still holds an action row: %v", container)
		}
	}
}

func TestApplyUpdateWithoutComponentsDropsRows(t *testing.T) {
	msg := ApplyUpdate(discord.NewMessageUpdate().WithEmbeds(richEmbed()))
	body := bodyOf(t, msg)
	if int(body["flags"].(float64))&int(discord.MessageFlagIsComponentsV2) == 0 {
		t.Errorf("flags = %v, want IS_COMPONENTS_V2", body["flags"])
	}
	if _, ok := body["embeds"]; ok {
		t.Errorf("embeds = %v, want gone", body["embeds"])
	}
}

func TestApplyUpdateKeepsOtherFlags(t *testing.T) {
	flags := discord.MessageFlagEphemeral
	msg := ApplyUpdate(discord.NewMessageUpdate().
		WithEmbeds(discord.Embed{Title: "T"}).
		WithComponents(discord.NewActionRow()).
		WithFlags(flags))
	if int(bodyOf(t, msg)["flags"].(float64)) != int(discord.MessageFlagEphemeral|discord.MessageFlagIsComponentsV2) {
		t.Errorf("flags = %v, want ephemeral plus IS_COMPONENTS_V2", *msg.Flags)
	}
}

func TestApplyUpdateWithoutEmbedsIsUntouched(t *testing.T) {
	msg := discord.NewMessageUpdate().WithComponents(discord.NewActionRow())
	got := ApplyUpdate(msg)
	if got.Flags != nil {
		t.Errorf("a component-only edit must stay legacy, got flags %v", *got.Flags)
	}
}

func TestLayoutTruncatesToCap(t *testing.T) {
	long := make([]byte, 0, 6000)
	for i := 0; i < 6000; i++ {
		long = append(long, 'x')
	}
	embed := discord.Embed{Title: "T", Description: string(long)}
	tree := layout("", []discord.Embed{embed}, nil)
	if tree == nil {
		t.Fatal("layout gave up on an over-cap embed, want a truncated tree")
	}
	if n := totalText(tree); n > maxText {
		t.Errorf("text = %d characters, want at most %d", n, maxText)
	}
}

func TestCollapsibleFoldsIntoContainer(t *testing.T) {
	fold := discord.NewCollapsible(discord.NewCollapsibleItem("Final turn", discord.NewTextDisplay("Ruby uses Petal Dash")))
	got := ApplyUpdate(discord.NewMessageUpdate().
		WithEmbeds(discord.Embed{Title: "Duel"}).
		WithComponents(fold))
	if got.Components == nil || len(*got.Components) != 1 {
		t.Fatalf("components = %v, want one container", got.Components)
	}
	container, ok := (*got.Components)[0].(discord.ContainerComponent)
	if !ok {
		t.Fatalf("top component = %T, want a container", (*got.Components)[0])
	}
	if last := container.Components[len(container.Components)-1]; last.Type() != discord.ComponentTypeCollapsible {
		t.Errorf("last container child = %T, want the collapsible", last)
	}
}

func TestTextCapReachesIntoCollapsibles(t *testing.T) {
	long := strings.Repeat("x", 5000)
	fold := discord.NewCollapsible(discord.NewCollapsibleItem("Log", discord.NewTextDisplay(long)))
	tree := layout("", []discord.Embed{{Title: "T"}}, []discord.LayoutComponent{fold})
	if n := totalText(tree); n > maxText {
		t.Errorf("text = %d characters, want at most %d", n, maxText)
	}
}

func TestCountComponentsCountsMenusAndCollapsibles(t *testing.T) {
	menu := discord.NewOverflowMenu(discord.NewOverflowMenuGroup(
		discord.NewDefaultMenuActionItem("A", "/a"),
		discord.NewDangerMenuActionItem("B", "/b"),
	))
	fold := discord.NewCollapsible(
		discord.NewCollapsibleItem("One", discord.NewTextDisplay("1"), discord.NewTextDisplay("2")),
		discord.NewCollapsibleItem("Two", discord.NewActionRow(discord.NewPrimaryButton("C", "/c"))),
	)
	tree := []discord.LayoutComponent{discord.NewActionRow(discord.NewPrimaryButton("Go", "/go"), menu), fold}
	// Row, button, menu with two items; collapsible, two texts, row, button.
	if got, want := countComponents(tree), (1+1+(1+2))+(1+2+(1+1)); got != want {
		t.Errorf("countComponents = %d, want %d", got, want)
	}
}

func TestCountComponentsCountsNested(t *testing.T) {
	embed := richEmbed()
	tree := layout("", []discord.Embed{embed}, []discord.LayoutComponent{discord.NewActionRow(discord.NewPrimaryButton("A", "/a"), discord.NewPrimaryButton("B", "/b"))})
	// Container, author, section with its two texts and accessory, two
	// field displays, gallery, separator, footer, row with two buttons.
	if got, want := countComponents(tree), 1+1+(1+2+1)+2+1+1+1+(1+2); got != want {
		t.Errorf("countComponents = %d, want %d", got, want)
	}
}
