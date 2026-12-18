package profile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/profilecard"
)

const (
	commandName        = "profile"
	commandDescription = "Your profile: level, wallet, selected card and badges"

	bannerFile = "profile.png"

	// avatarTimeout bounds fetching the Discord avatar: past it, the
	// banner draws the player's initial instead.
	avatarTimeout = 2 * time.Second
)

type profileCommand struct {
	deps *deps.Deps
	http *http.Client
}

func ProfileCommand(deps *deps.Deps) builder.Command {
	cmd := profileCommand{deps: deps, http: &http.Client{Timeout: avatarTimeout}}

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionUser{
					Name:        "user",
					Description: "Whose profile to see (yours by default)",
				},
			},
		},
		Handler: cmd.HandleCommand,
	}
}

// numbers are the counts the profile shows, read with COUNT queries rather
// than by loading every card and box.
type numbers struct {
	cards, boxes int64
}

func (cmd *profileCommand) HandleCommand(event *handler.CommandEvent) error {
	user := event.User()
	if target, ok := event.SlashCommandInteractionData().OptUser("user"); ok {
		user = target
	}

	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, user.ID, models.WithSelectedCard, models.WithLimits)
	if errors.Is(err, models.ErrNoPlayer) && user.ID != event.User().ID {
		return event.CreateMessage(ui.Ephemeral(user.EffectiveName() + " has not begun their adventure yet."))
	}
	if err != nil {
		return err
	}

	// Fetching the avatar and drawing take a moment: answer first.
	if err := event.DeferCreateMessage(false); err != nil {
		return err
	}

	var n numbers
	if n.cards, err = cmd.deps.DB.Cards.Where(ant.Eq(&models.Cards.PlayerID, player.ID)).Count(event.Ctx); err != nil {
		return err
	}
	if n.boxes, err = cmd.deps.DB.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, player.ID)).Count(event.Ctx); err != nil {
		return err
	}

	held, err := badges.ForPlayer(event.Ctx, cmd.deps.DB, player.ID)
	if err != nil {
		return err
	}

	var banner bytes.Buffer
	if err := profilecard.Render(&banner, cmd.banner(event.Ctx, user, player, n, held, time.Now())); err != nil {
		// Without the banner, everything it shows goes in an embed.
		slog.Error("could not draw a profile banner", "err", err, "player_id", player.ID)
		_, err = event.UpdateInteractionResponse(discord.NewMessageUpdate().AddEmbeds(cmd.fallbackEmbed(user, player, held, n)))
		return err
	}

	_, err = event.UpdateInteractionResponse(discord.NewMessageUpdate().AddFiles(discord.NewFile(bannerFile, "", &banner)))
	return err
}

// banner is what the profile banner shows.
func (cmd *profileCommand) banner(ctx context.Context, user discord.User, p *models.Player, n numbers, held []badges.Earned, now time.Time) profilecard.Profile {
	dungeons := p.GetDungeonState()

	profile := profilecard.Profile{
		Name:     user.EffectiveName(),
		Avatar:   cmd.avatar(ctx, user),
		Level:    p.Level,
		XP:       p.ExperiencePoints,
		XPToNext: p.ExperiencePointsThreshold,
		Tiles: []profilecard.Tile{
			{Label: "Liens", Value: profilecard.Compact(p.Liens) + " Ⱡ"},
			{Label: "Gold stars", Value: profilecard.Number(p.GoldStars)},
			{Label: "In auctions", Value: profilecard.Compact(p.LiensInAuction) + " Ⱡ"},
			{Label: "Cards", Value: fmt.Sprintf("%d / %d", n.cards, p.MaxSlots(cmd.deps.Config.App.BackpackSize))},
			{Label: "Boxes", Value: fmt.Sprintf("%d / %d", n.boxes, p.BackpackLevel)},
			{Label: "Dungeons", Value: fmt.Sprintf("%d / %d left", dungeons.Left, dungeons.Max)},
		},
		Badges: badgeNames(held),
		Status: statusLines(p, dungeons, now),
	}

	if c := p.SelectedCard; c != nil {
		card := &profilecard.Card{Title: fmt.Sprintf("Lv %d %s", c.Level, cardName(c)), Rarity: int(c.Rarity)}
		if art, err := cardArt(c.CardType); err == nil {
			card.Art = art
		} else {
			slog.Warn("no art for the selected card", "err", err, "card_type", c.CardType)
		}
		profile.Card = card
	}

	return profile
}

// avatar fetches the user's Discord avatar, nil when it cannot be had in
// time: the banner then draws their initial.
func (cmd *profileCommand) avatar(ctx context.Context, user discord.User) image.Image {
	ctx, cancel := context.WithTimeout(ctx, avatarTimeout)
	defer cancel()

	url := user.EffectiveAvatarURL(discord.WithFormat(discord.FileFormatPNG), discord.WithSize(128))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil
	}
	resp, err := cmd.http.Do(req)
	if err != nil {
		slog.Warn("could not fetch an avatar", "err", err)
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	img, err := png.Decode(resp.Body)
	if err != nil {
		return nil
	}
	return img
}

func cardArt(cardType string) (image.Image, error) {
	r, err := cards.GetEmbeddableImage(cardType, "battle", "png")
	if err != nil {
		return nil, err
	}
	return png.Decode(r)
}

func cardName(c *models.Card) string {
	if def := c.Primitive(); def != nil {
		return def.Name
	}
	return c.CardType
}
