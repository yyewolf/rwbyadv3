// Package stats is the /stats command: a bot-wide overview embed.
package general

import (
	"fmt"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	statsName        = "stats"
	statsDescription = "Check the bot's stats"
)

// startedAt is when the process began, for the uptime line.
var startedAt = time.Now()

type statsCommand struct {
	deps *deps.Deps
}

// StatsCommand builds the /stats command.
func StatsCommand(deps *deps.Deps) builder.Command {
	var cmd statsCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        statsName,
			Description: statsDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

// statsCommands returns the stats commands.
func statsCommands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		StatsCommand(deps),
	}
}

// rarityCount is one row of the cards-per-rarity projection.
type rarityCount struct {
	Rarity int
	Count  int64
}

// rarityCounts names rarityCount's columns in the projection below.
var rarityCounts = ant.Fields[rarityCount]()

func (cmd *statsCommand) HandleCommand(event *handler.CommandEvent) error {
	db := cmd.deps.DB

	players, err := db.Players.Count(event.Ctx)
	if err != nil {
		return err
	}

	totalCards, err := db.Cards.Count(event.Ctx)
	if err != nil {
		return err
	}

	byRarity, err := ant.Project[rarityCount](
		db.Cards.GroupBy(&models.Cards.Rarity),
		ant.Into(&rarityCounts.Rarity, &models.Cards.Rarity),
		ant.IntoExpr(&rarityCounts.Count, ant.Count()),
	).All(event.Ctx)
	if err != nil {
		return err
	}

	listings, err := db.Listings.Count(event.Ctx)
	if err != nil {
		return err
	}

	auctions, err := db.Auctions.Count(event.Ctx)
	if err != nil {
		return err
	}

	duelsToday, err := db.Duels.
		Where(
			ant.Eq(&models.Duels.Status, models.DuelFinished),
			ant.Gte(&models.Duels.UpdatedAt, startOfDay(time.Now())),
		).
		Count(event.Ctx)
	if err != nil {
		return err
	}

	guilds := 0
	for range cmd.deps.Client.Caches.Guilds() {
		guilds++
	}

	embed := discord.NewEmbed().
		WithTitle("Bot stats").
		WithColor(cmd.deps.Config.App.BotColor).
		AddField(
			"Players :",
			strings.Join([]string{
				fmt.Sprintf("Players : **%d**", players),
				fmt.Sprintf("Cards : **%d**", totalCards),
				"By rarity : " + rarityBreakdown(byRarity),
			}, "\n"),
			true,
		).
		AddField(
			"Activity :",
			strings.Join([]string{
				fmt.Sprintf("Active listings : **%d**", listings),
				fmt.Sprintf("Active auctions : **%d**", auctions),
				fmt.Sprintf("Duels finished today : **%d**", duelsToday),
			}, "\n"),
			true,
		).
		AddField(
			"Runtime :",
			strings.Join([]string{
				fmt.Sprintf("Servers : **%d**", guilds),
				fmt.Sprintf("Uptime : **%s**", formatUptime(time.Since(startedAt))),
				fmt.Sprintf("Version : **%s**", versionLabel(cmd.deps.Config.App.Version)),
			}, "\n"),
			true,
		).
		WithEmbedFooter(cmd.deps.Footer())

	return event.CreateMessage(discord.NewMessageCreate().AddEmbeds(embed))
}

// versionLabel is what /stats shows as the running release: the version the
// chart injects (APP_VERSION == image tag), or "dev" for local runs, which
// deploy nothing.
func versionLabel(version string) string {
	if version == "" {
		return "dev"
	}

	return version
}

// startOfDay is midnight of the day now falls in.
func startOfDay(now time.Time) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location())
}

// rarityNames are the rarities' short names, common to collector.
var rarityNames = []string{"Common", "Uncommon", "Rare", "Very rare", "Legendary", "Collector"}

// rarityBreakdown renders the cards-per-rarity counts, common to collector.
func rarityBreakdown(counts []rarityCount) string {
	byRarity := make(map[int]int64, len(counts))
	for _, c := range counts {
		byRarity[c.Rarity] = c.Count
	}

	var parts []string
	for r, name := range rarityNames {
		parts = append(parts, fmt.Sprintf("%s %d", name, byRarity[r]))
	}

	return strings.Join(parts, ", ")
}

// formatUptime renders a duration as days, hours and minutes, dropping the
// leading zero units.
func formatUptime(d time.Duration) string {
	days := int64(d.Hours()) / 24
	hours := int64(d.Hours()) % 24
	minutes := int64(d.Minutes()) % 60

	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	default:
		return fmt.Sprintf("%dm", minutes)
	}
}
