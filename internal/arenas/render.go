package arenas

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/yyewolf/rwbyadv3/internal/banner"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// refreshEvery debounces the arena message: many players hitting at once
// redraw it at most once per 5 seconds.
const refreshEvery = 5 * time.Second

// Refresher redraws the arenas' messages, at most one edit per refreshEvery
// for each arena. The process has one.
type Refresher struct {
	deps *deps.Deps

	mu     sync.Mutex
	timers map[uuid.UUID]*time.Timer
}

// NewRefresher builds the process's refresher.
func NewRefresher(d *deps.Deps) *Refresher {
	return &Refresher{deps: d, timers: map[uuid.UUID]*time.Timer{}}
}

// Schedule redraws the arena's message soon, along with whatever else changes
// it by then.
func (r *Refresher) Schedule(arenaID uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.timers[arenaID]; ok {
		return
	}
	r.timers[arenaID] = time.AfterFunc(refreshEvery, func() {
		r.mu.Lock()
		delete(r.timers, arenaID)
		r.mu.Unlock()

		ctx := context.Background()
		a, err := r.deps.DB.Arenas.Find(ctx, arenaID)
		if err != nil {
			return
		}
		if err := EditMessage(ctx, r.deps, a); err != nil {
			slog.Error("could not refresh the arena message", "err", err, "arena_id", arenaID)
		}
	})
}

// arenaEmbed is the arena's public message: the boss, its art, the shared
// pool and the deadline. withImage attaches the boss art, which only the
// first post carries; a redraw would otherwise re-upload it.
func arenaEmbed(a *models.Arena, withImage bool) (discord.Embed, *discord.File) {
	name := a.BossType
	if def := cards.Cards[a.BossType]; def != nil {
		name = def.Name
	}

	var desc strings.Builder
	desc.WriteString(fmt.Sprintf("%s %d / %d\n", duels.Bar(a.DamageDealt, a.MaxHealth), a.DamageDealt, a.MaxHealth))
	desc.WriteString(fmt.Sprintf("Ends <t:%d:R>", a.EndsAt.Unix()))
	if a.Status == models.ArenaActive {
		desc.WriteString("\nPress Join to fight in the Activity.")
	}

	switch a.Status {
	case models.ArenaWon:
		desc.WriteString("\n\nThe pool is empty: the arena was won, the loot has been paid.")
	case models.ArenaLost:
		desc.WriteString("\n\nThe arena ran out of time: the boss escaped.")
	}

	embed := discord.NewEmbed().
		WithTitlef("⚔️ A %s appeared! Join with your selected card", name).
		WithColor(0x2b2d31).
		WithDescription(desc.String())

	if !withImage {
		return embed, nil
	}

	// Bosses have no rarity: the Grimm stand in the highest tier's red.
	img, err := cards.Portrait(a.BossType, len(banner.Rarities)-1)
	if err != nil {
		return embed, nil
	}
	file := discord.NewFile("boss.png", "", img)
	return embed.WithImage("attachment://boss.png"), file
}

// JoinRow is the arena message's single button.
func JoinRow(a *models.Arena) discord.LayoutComponent {
	return discord.NewActionRow(
		discord.NewPrimaryButton("Join the fight", fmt.Sprintf("/grimm/arena/join/%s", a.ID)),
	)
}

// EditMessage redraws the arena's public message from the row: the pool
// while it runs, the outcome once it ended. A message that was never
// posted, or an app without a client, is skipped.
func EditMessage(ctx context.Context, d *deps.Deps, a *models.Arena) error {
	if d.Client == nil || a.ChannelID == "" || a.MessageID == "" {
		return nil
	}

	ch, err := snowflake.Parse(a.ChannelID)
	if err != nil {
		return err
	}
	msg, err := snowflake.Parse(a.MessageID)
	if err != nil {
		return err
	}

	embed, _ := arenaEmbed(a, false)

	_, err = d.Client.Rest.UpdateMessage(ch, msg, arenaUpdate(a, embed))
	return err
}

// arenaUpdate is the arena's public message for its status. The components
// are always explicit: an omitted list would leave the Join button on an
// ended arena, so it is cleared then.
func arenaUpdate(a *models.Arena, embed discord.Embed) discord.MessageUpdate {
	update := discord.NewMessageUpdate().WithEmbeds(embed)
	if a.Status == models.ArenaActive {
		return embedv2.ApplyUpdate(update.WithComponents(JoinRow(a)))
	}
	// A non-nil empty slice serialises to "components":[]: embedv2 turns it
	// into the container without rows, which clears the Join button while
	// keeping the message a valid Components V2 message.
	return embedv2.ApplyUpdate(update.WithComponents([]discord.LayoutComponent{}...))
}
