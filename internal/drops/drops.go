// Package drops gives players loot boxes for chatting in a server.
package drops

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/dice"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	// ChancePermille is how many rolls in 1000 drop a box.
	ChancePermille = 15
	// RarePct is how many dropped boxes in 100 are rare.
	RarePct = 5
	// DailyCap is how many boxes chatting can drop to a player per day.
	DailyCap = 3
)

// Sender is the slice of rest.Rest the announcements need.
type Sender interface {
	CreateMessage(channelID snowflake.ID, messageCreate discord.MessageCreate, opts ...rest.RequestOpt) (*discord.Message, error)
}

// Deps is what a box drop reads: the guild setting and the grant from the
// database, the Discord REST client the announcement goes out through, and
// the command mentions for the /open link. Discord may be nil (tests): the
// box is still granted, only the announcement is skipped. So may
// CommandMention: the link falls back to plain /open.
type Deps struct {
	DB             *models.DB
	Discord        Sender
	CommandMention func(string) string
}

// Roll turns two dice into a drop: drop is uniform in [0, 1000), rare in
// [0, 100).
func Roll(drop, rare int) (models.LootBoxType, bool) {
	if drop >= ChancePermille {
		return "", false
	}
	if rare < RarePct {
		return models.LootBoxRare, true
	}
	return models.LootBoxClassic, true
}

// MaybeDrop rolls a drop for one chat message and announces it. It runs in a
// goroutine from the message handler.
func MaybeDrop(ctx context.Context, d Deps, playerID, guildID, channelID string) {
	drop(ctx, d, playerID, guildID, channelID, dice.RandN(0, 1000), dice.RandN(0, 100))
}

// drop is MaybeDrop with its dice already thrown. The dice come first: almost
// every message ends there, without a query.
func drop(ctx context.Context, d Deps, playerID, guildID, channelID string, dropRoll, rareRoll int) {
	boxType, ok := Roll(dropRoll, rareRoll)
	if !ok {
		return
	}

	setting, err := d.DB.GuildSettingFor(ctx, guildID)
	if err != nil {
		slog.Error("could not load the guild setting for a box drop", "err", err, "guild_id", guildID)
		return
	}
	if !setting.BoxDropsEnabled {
		return
	}

	granted, err := Grant(ctx, d.DB, playerID, boxType)
	if err != nil {
		slog.Error("could not grant a dropped box", "err", err, "user_id", playerID)
		return
	}
	if !granted || d.Discord == nil {
		return
	}

	channel, err := snowflake.Parse(channelFor(setting, channelID))
	if err != nil {
		slog.Error("could not parse the drop channel", "err", err, "guild_id", guildID)
		return
	}

	open := "`/open`"
	if d.CommandMention != nil {
		if mention := d.CommandMention("open"); mention != "" {
			open = mention
		}
	}
	if _, err := d.Discord.CreateMessage(channel, Announcement(playerID, boxType, open), rest.WithCtx(ctx)); err != nil {
		slog.Error("could not announce a dropped box", "err", err, "guild_id", guildID)
	}
}

// Grant gives a player one dropped box, unless they had DailyCap today. The
// limit row is held, so racing messages cannot pass the cap.
func Grant(ctx context.Context, db *models.DB, playerID string, boxType models.LootBoxType) (bool, error) {
	granted := false
	err := db.Tx(ctx, func(tx *models.DB) error {
		limits, err := lockLimits(ctx, tx, playerID)
		if err != nil {
			return err
		}
		if limits.BoxDropsToday >= DailyCap {
			return nil
		}

		limits.BoxDropsToday++
		if _, err := tx.PlayerLimits.UpdateMany(ctx, []*models.PlayerLimit{limits},
			ant.F(&models.PlayerLimits.BoxDropsToday),
		); err != nil {
			return err
		}

		granted = true
		if err := tx.LootBoxes.Insert(ctx, &models.LootBox{PlayerID: playerID, Type: boxType}); err != nil {
			return err
		}
		return ledger.Record(ctx, tx, ledger.Event{
			Kind:     ledger.KindBoxGiven,
			Source:   ledger.SourceDrop,
			PlayerID: playerID,
			Data:     map[string]any{"box": string(boxType)},
		})
	})
	if err != nil {
		return false, err
	}
	return granted, nil
}

// lockLimits loads a player's limit row and holds it, creating the row when
// missing.
func lockLimits(ctx context.Context, tx *models.DB, playerID string) (*models.PlayerLimit, error) {
	held := func() (*models.PlayerLimit, error) {
		return tx.PlayerLimits.
			Where(ant.Eq(&models.PlayerLimits.PlayerID, playerID)).
			ForUpdate().
			Single(ctx)
	}

	limits, err := held()
	if !models.IsNotFound(err) {
		return limits, err
	}

	// A concurrent creator may have made the row: keep theirs.
	if _, err := tx.PlayerLimits.Upsert(ctx,
		&models.PlayerLimit{PlayerID: playerID, DungeonsLeft: models.MaxDungeons},
		ant.OnConflict(&models.PlayerLimits.PlayerID).DoNothing(),
	); err != nil {
		return nil, err
	}
	return held()
}

// channelFor is where a server hears of a drop: its announcement channel when
// it set one, else where the player was chatting.
func channelFor(s *models.GuildSetting, chatChannelID string) string {
	if s.NotificationChannelID != nil && *s.NotificationChannelID != "" {
		return *s.NotificationChannelID
	}
	return chatChannelID
}

// Announcement is the public line naming who found which box. It pings no one.
func Announcement(playerID string, boxType models.LootBoxType, openMention string) discord.MessageCreate {
	name := "Classic box"
	if boxType == models.LootBoxRare {
		name = "Rare box"
	}
	return discord.NewMessageCreate().
		WithContent(fmt.Sprintf("📦 <@%s> found a **%s**! Open it with %s.", playerID, name, openMention)).
		WithAllowedMentions(&discord.AllowedMentions{})
}
