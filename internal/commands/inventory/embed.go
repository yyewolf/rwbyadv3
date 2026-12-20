package inventory

import (
	"context"
	"fmt"
	"strconv"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// view is one paginated card listing: /inventory or /favorite list.
type view struct {
	prefix       string                       // component custom id prefix, without the leading slash
	title        func(username string) string // embed title
	emptyMessage string                       // what to show when no card passes
}

var (
	inventoryView = view{
		prefix:       "inventory",
		title:        func(username string) string { return fmt.Sprintf("%s's inventory :", username) },
		emptyMessage: "You have no cards to be shown.",
	}
	favoritesView = view{
		prefix:       "favorites",
		title:        func(username string) string { return fmt.Sprintf("%s's favorites :", username) },
		emptyMessage: "You have no favorite cards yet.",
	}
)

// generateCards renders one paginated card listing of a player. Filters ride
// in the pagination custom ids; the global card number of a shown card stays
// the one /info answers to, whatever the filters pick.
func generateCards(ctx context.Context, deps *deps.Deps, user discord.User, page int, filters *Filters, v view, p *paginator) (discord.Embed, discord.LayoutComponent, error) {
	playerID := user.ID.String()

	embed := ui.Embed(deps, v.title(user.EffectiveName())).
		WithDescriptionf("To select a character, please use %s.", deps.CommandMention("select"))

	favorites, err := deps.DB.PlayerFavoriteCardIDs(ctx, playerID)
	if err != nil {
		return discord.Embed{}, nil, err
	}

	available, err := models.WithCardDetails(deps.DB.PlayerCards(playerID)).
		Where(ant.Eq(&models.Cards.Available, true)).
		All(ctx)
	if err != nil {
		return discord.Embed{}, nil, err
	}

	type shownCard struct {
		number int
		card   *models.Card
	}

	var cards []shownCard
	for i, card := range available {
		if !filters.Match(card, favorites) {
			continue
		}
		cards = append(cards, shownCard{number: i + 1, card: card})
	}

	pg := ui.Paginate(len(cards), page)

	var field discord.EmbedField
	field.Name = fmt.Sprintf("Cards (%s) :", pg.Label())

	for _, shown := range cards[pg.Lo:pg.Hi] {
		line := fmt.Sprintf("`N°%d | %s`", shown.number, shown.card.FullString())
		if shown.card.IsGrimm() {
			line = "🐺 " + line
		}
		if favorites[shown.card.ID] {
			line = "⭐ " + line
		}
		field.Value += line + "\n"
	}

	if pg.Count == 0 {
		field.Name = "Cards :"
		field.Value = v.emptyMessage
		if filters != nil && (filters.Name != "" || filters.Kind != "" || filters.Rarity != nil || filters.MinLevel != nil) {
			field.Value = "No card matches your filters."
		}
	}

	embed = embed.AddFields(field)

	return embed, p.buttons(v.prefix, playerID, pg.Index, filters), nil
}

// paginator builds the pagination buttons of one card listing. Filters ride
// in the custom id; when they do not fit (Discord caps custom ids at 100
// characters), the store keeps them under a short key instead.
type paginator struct {
	store *FiltersStore
}

func (p *paginator) buttons(prefix, playerID string, page int, filters *Filters) discord.LayoutComponent {
	token := filterTokenNone
	if !filters.Empty() {
		token = filters.Encode()
	}

	id := func(action string) string {
		return fmt.Sprintf("/%s/%s/%d/%s/%s", prefix, playerID, page, token, action)
	}

	if len(id(ui.ActionRefresh)) > maxCustomIDLength {
		token = p.store.Put(filters)
	}

	return ui.PageButtons(id)
}

// turn is the pagination button handler of view v. force, when set, pins
// filters the view always applies, whatever the custom id carries.
func (p *paginator) turn(deps *deps.Deps, v view, force func(*Filters) *Filters) handler.ButtonComponentHandler {
	return func(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
		if ok, err := ui.OwnsMenu(event, event.Vars["player_id"]); !ok {
			return err
		}

		page, _ := strconv.Atoi(event.Vars["page"])
		filters, _ := DecodeFilters(event.Vars["filters"], p.store)
		if force != nil {
			filters = force(filters)
		}

		embed, buttons, err := generateCards(event.Ctx, deps, event.User(), ui.Turn(page, event.Vars["action"]), filters, v, p)
		if err != nil {
			return err
		}

		return event.UpdateMessage(embedv2.ApplyUpdate(discord.NewMessageUpdate().AddEmbeds(embed).AddComponents(buttons)))
	}
}

// show answers a command with the first page of view v.
func (p *paginator) show(deps *deps.Deps, v view, event *handler.CommandEvent, filters *Filters) error {
	embed, buttons, err := generateCards(event.Ctx, deps, event.User(), 0, filters, v, p)
	if err != nil {
		return err
	}
	return ui.Reply(event, embed, buttons)
}

// filtersFromOptions reads the /inventory options into filters, nil when
// none was given.
func filtersFromOptions(data discord.SlashCommandInteractionData) *Filters {
	var filters Filters

	if name, ok := data.OptString("name"); ok && name != "" {
		filters.Name = name
	}
	if kind, ok := data.OptString("type"); ok {
		switch CardKind(kind) {
		case KindCharacters:
			filters.Kind = KindCharacters
		case KindGrimm:
			filters.Kind = KindGrimm
		}
	}
	if rarity, ok := data.OptInt("rarity"); ok {
		filters.Rarity = &rarity
	}
	if minLevel, ok := data.OptInt("min_level"); ok {
		filters.MinLevel = &minLevel
	}
	if favorites, ok := data.OptBool("favorites"); ok && favorites {
		filters.Favorites = true
	}

	if filters.Empty() {
		return nil
	}

	return &filters
}
