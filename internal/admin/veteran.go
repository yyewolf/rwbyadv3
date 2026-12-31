package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
)

// GiveVeteranPack gives the whole welcome-back pack by hand, badge included,
// for a v1 player the import missed. set picks the special box's team; ""
// keeps the imported one. A player who had the pack is refused unless again
// says to give another. It sends the message an imported veteran gets.
func (s *Service) GiveVeteranPack(ctx context.Context, a Action, set string, again bool) (string, error) {
	if set != "" && !slices.Contains(veterans.MainSets, set) {
		return "", Refused("The pack has no box of this team.")
	}
	if err := a.check(); err != nil {
		return "", err
	}

	var player *models.Player
	var pack *veterans.Claimed
	// Not act: the veterans job locks the veteran row before it touches the
	// player, and locking the other way round could deadlock with it.
	err := s.deps.DB.Tx(ctx, func(tx *models.DB) error {
		var err error
		player, err = tx.Players.Find(ctx, a.PlayerID)
		if models.IsNotFound(err) {
			return models.ErrNoPlayer
		}
		if err != nil {
			return err
		}
		pack, err = veterans.Give(ctx, tx, ledger.SourceAdmin, player.ID, set, again, cards.Cards, time.Now())
		if err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{
			"what": "give_veteran_pack", "set": pack.SetID, "again": again,
		})
	})
	if errors.Is(err, veterans.ErrClaimed) {
		return "", Refused(player.Username + " already received the veteran pack.")
	}
	if err != nil {
		return "", err
	}

	if s.deps.Jobs != nil {
		veterans.Welcome(veterans.Deps{Jobs: s.deps.Jobs, Config: s.deps.Config}, player, pack)
	}

	a.log("give_veteran_pack", "set", pack.SetID, "again", again)
	return fmt.Sprintf("Gave the veteran pack (%s) to %s.", pack.SetID, player.Username), nil
}
