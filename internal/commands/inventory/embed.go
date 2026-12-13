package inventory

import (
	"context"
	"fmt"
	"math"

	"github.com/disgoorg/disgo/discord"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

var (
	perPage = 10.0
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
func generateCards(deps *deps.Deps, username string, currentPlayer *models.Player, page int, filters *Filters, v view, p *paginator) (discord.Embed, discord.LayoutComponent, error) {
	embed := discord.NewEmbed()
	embed = embed.WithTitle(v.title(username))
	embed = embed.WithDescriptionf("To select a character, please use %s.", deps.CommandMention("select"))
	embed = embed.WithColor(deps.Config.App.BotColor)
	embed = embed.WithEmbedFooter(deps.Footer())

	favorites, err := deps.DB.PlayerFavoriteCardIDs(context.Background(), currentPlayer.ID)
	if err != nil {
		return discord.Embed{}, nil, err
	}

	available, err := models.WithCardDetails(deps.DB.PlayerCards(currentPlayer.ID)).
		Where(ant.Eq(&models.Cards.Available, true)).
		All(context.Background())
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

	count := len(cards)

	maxPage := int(math.Ceil(float64(count)/perPage)) - 1

	var field discord.EmbedField

	if page < 0 {
		page = maxPage
	}
	if page > maxPage {
		page = 0
	}

	top := (page + 1) * int(perPage)
	if top > count {
		top = count
	}
	bottom := page * int(perPage)
	if bottom < 0 {
		bottom = 0
	}
	if bottom > top {
		bottom = top
	}

	field.Name = fmt.Sprintf("Cards (page %d/%d) :", page+1, maxPage+1)

	for _, shown := range cards[bottom:top] {
		line := fmt.Sprintf("`N°%d | %s`", shown.number, shown.card.FullString())
		if shown.card.IsGrimm() {
			line = "🐺 " + line
		}
		if favorites[shown.card.ID] {
			line = "⭐ " + line
		}
		field.Value += line + "\n"
	}

	if count == 0 {
		field.Name = "Cards :"
		field.Value = v.emptyMessage
		if filters != nil && (filters.Name != "" || filters.Kind != "" || filters.Rarity != nil || filters.MinLevel != nil) {
			field.Value = "No card matches your filters."
		}
	}

	embed = embed.AddFields(field)

	return embed, p.buttons(v.prefix, currentPlayer.ID, page, filters), nil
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

	if len(id(componentActionRefresh)) > maxCustomIDLength {
		token = p.store.Put(filters)
	}

	return discord.NewActionRow(
		discord.NewSecondaryButton("◀️ Prev", id(componentActionPrev)),
		discord.NewSecondaryButton("🔄 Refresh", id(componentActionRefresh)),
		discord.NewSecondaryButton("▶️ Next", id(componentActionNext)),
	)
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

// inventoryUsername is how the player is named in embed titles.
func inventoryUsername(user discord.User) string {
	if user.GlobalName != nil {
		return *user.GlobalName
	}

	return user.Username
}
