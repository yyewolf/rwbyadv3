package admin

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/market"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/shop"
)

// The most an admin sets at once.
const (
	MaxBackpack    = 1000
	MaxBoostHours  = 30 * 24
	MaxSuspendDays = 365
)

// Account is what the panel shows of a player beside their balances: their
// limits, their suspension and what they have on the market.
type Account struct {
	Player   *models.Player
	Limits   *models.PlayerLimit
	Listings []*models.Listing
	Auctions []*models.Auction
}

// Account reads a player's account.
func (s *Service) Account(ctx context.Context, playerID string) (*Account, error) {
	player, err := s.deps.DB.Players.Find(ctx, playerID)
	if models.IsNotFound(err) {
		return nil, models.ErrNoPlayer
	}
	if err != nil {
		return nil, err
	}

	// Players from before the limits have no row until they need one.
	limits, err := s.deps.DB.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, playerID)).First(ctx)
	if models.IsNotFound(err) {
		limits = &models.PlayerLimit{PlayerID: playerID, DungeonsLeft: models.MaxDungeons}
	} else if err != nil {
		return nil, err
	}

	account := &Account{Player: player, Limits: limits}
	if account.Listings, err = s.deps.Market.Listings().Where(ant.Eq(&models.Listings.PlayerID, playerID)).All(ctx); err != nil {
		return nil, err
	}
	if account.Auctions, err = s.deps.Market.Auctions().Where(ant.Eq(&models.Auctions.PlayerID, playerID)).All(ctx); err != nil {
		return nil, err
	}
	return account, nil
}

// ResetLimits clears a player's daily counters: duels, Grimm fights and
// arenas reward again, and chat pays XP and drops boxes again.
func (s *Service) ResetLimits(ctx context.Context, a Action) (string, error) {
	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		limits, err := tx.LockLimits(ctx, player.ID)
		if err != nil {
			return err
		}
		if _, err := tx.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.ID, limits.ID)).Update(ctx,
			ant.Set(&models.PlayerLimits.DuelsRewardedToday, 0),
			ant.Set(&models.PlayerLimits.GrimmRewardedToday, 0),
			ant.Set(&models.PlayerLimits.ArenasRewardedToday, 0),
			ant.Set(&models.PlayerLimits.ChatXPRewardedToday, 0),
			ant.Set(&models.PlayerLimits.BoxDropsToday, 0),
		); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{"what": "reset_limits"})
	})
	if err != nil {
		return "", err
	}

	a.log("reset_limits")
	return fmt.Sprintf("Reset the daily limits of %s.", player.Username), nil
}

// RefillDungeons gives a player all their dungeon runs back.
func (s *Service) RefillDungeons(ctx context.Context, a Action) (string, error) {
	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		limits, err := tx.LockLimits(ctx, player.ID)
		if err != nil {
			return err
		}
		if limits.DungeonsLeft >= models.MaxDungeons {
			return Refused(player.Username + " already has all their dungeon runs.")
		}
		if _, err := tx.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.ID, limits.ID)).Update(ctx,
			ant.Set(&models.PlayerLimits.DungeonsLeft, models.MaxDungeons),
			ant.Set(&models.PlayerLimits.DungeonsResetAt, time.Time{}),
		); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{"what": "refill_dungeons", "before": limits.DungeonsLeft})
	})
	if err != nil {
		return "", err
	}

	a.log("refill_dungeons")
	return fmt.Sprintf("Gave %s their dungeon runs back.", player.Username), nil
}

// SetBackpack sets a player's backpack level. A smaller one drops no card:
// they must make room before they get another.
func (s *Service) SetBackpack(ctx context.Context, a Action, level int64) (string, error) {
	if level < 1 || level > MaxBackpack {
		return "", Refused(fmt.Sprintf("The backpack level must be between 1 and %d.", MaxBackpack))
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		if player.BackpackLevel == level {
			return Refused("Nothing changed.")
		}
		if err := tx.UpdatePlayer(ctx, player.ID, ant.Set(&models.Players.BackpackLevel, level)); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{
			"what": "set_backpack", "before": player.BackpackLevel, "after": level,
		})
	})
	if err != nil {
		return "", err
	}

	a.log("set_backpack", "level", level)
	return fmt.Sprintf("%s now has a level %d backpack.", player.Username, level), nil
}

// GiveBoost adds hours of XP boost, on top of the one running like in the
// shop. No hours ends the running one.
func (s *Service) GiveBoost(ctx context.Context, a Action, hours int64) (string, error) {
	if hours < 0 || hours > MaxBoostHours {
		return "", Refused(fmt.Sprintf("The boost must be between 0 and %d hours.", MaxBoostHours))
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		now := time.Now()
		active := player.XPBoostActive(now)
		if hours == 0 && !active {
			return Refused(player.Username + " has no XP boost running.")
		}

		var until *time.Time
		if hours > 0 {
			var running time.Time
			if active {
				running = *player.XPBoostUntil
			}
			end := shop.BoostEnd(running, active, now, hours)
			until = &end
		}
		if err := tx.UpdatePlayer(ctx, player.ID, ant.Set(&models.Players.XPBoostUntil, until)); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{"what": "xp_boost", "hours": hours})
	})
	if err != nil {
		return "", err
	}

	a.log("xp_boost", "hours", hours)
	if hours == 0 {
		return fmt.Sprintf("Ended the XP boost of %s.", player.Username), nil
	}
	return fmt.Sprintf("Gave %d hours of XP boost to %s.", hours, player.Username), nil
}

// Suspend keeps a player out of the game for days, or for good with 0. What
// they have on the market stays: cancel it apart. A bot admin is refused, so
// no admin can lock another out of the panel.
func (s *Service) Suspend(ctx context.Context, a Action, days int) (string, error) {
	if days < 0 || days > MaxSuspendDays {
		return "", Refused(fmt.Sprintf("A suspension lasts 1 to %d days, or for good.", MaxSuspendDays))
	}
	if s.deps.Config.IsAdmin(a.PlayerID) {
		return "", Refused("A bot admin cannot be suspended.")
	}

	until := models.SuspendedForGood
	if days > 0 {
		until = time.Now().AddDate(0, 0, days)
	}
	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		if err := tx.UpdatePlayer(ctx, player.ID, ant.Set(&models.Players.SuspendedUntil, &until)); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{"what": "suspend", "days": days})
	})
	if err != nil {
		return "", err
	}

	a.log("suspend", "days", days)
	if days == 0 {
		return fmt.Sprintf("Suspended %s for good.", player.Username), nil
	}
	return fmt.Sprintf("Suspended %s for %d days.", player.Username, days), nil
}

// Unsuspend lets a suspended player back in.
func (s *Service) Unsuspend(ctx context.Context, a Action) (string, error) {
	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		if !player.Suspended(time.Now()) {
			return Refused(player.Username + " is not suspended.")
		}
		if err := tx.UpdatePlayer(ctx, player.ID, ant.Set(&models.Players.SuspendedUntil, (*time.Time)(nil))); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{"what": "unsuspend"})
	})
	if err != nil {
		return "", err
	}

	a.log("unsuspend")
	return fmt.Sprintf("%s can play again.", player.Username), nil
}

// CancelListing takes a player's listing off the market; they get the card
// back.
func (s *Service) CancelListing(ctx context.Context, a Action, id uuid.UUID) (string, error) {
	if err := a.check(); err != nil {
		return "", err
	}
	gone := Refused("This listing was just sold or removed.")
	listing, err := s.deps.Market.Listings().
		Where(ant.Eq(&models.Listings.ID, id), ant.Eq(&models.Listings.PlayerID, a.PlayerID)).
		Single(ctx)
	if models.IsNotFound(err) {
		return "", gone
	}
	if err != nil {
		return "", err
	}

	err = s.deps.Market.Unlist(ctx, listing, func(tx *models.DB) error {
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{
			"what": "cancel_listing", "type": listing.Card.CardType, "price": listing.Price,
		}, ledger.WithCard(listing.CardID), ledger.WithRef(id.String()))
	})
	if errors.Is(err, market.ErrListingGone) {
		return "", gone
	}
	if err != nil {
		return "", err
	}

	a.log("cancel_listing", "listing", id)
	return fmt.Sprintf("Removed the listing of %s. %s has the card back.", cardName(listing.Card.CardType), listing.OwnedBy.Username), nil
}

// CancelAuction calls a player's auction off: the highest bidder is refunded
// and the player gets the card back.
func (s *Service) CancelAuction(ctx context.Context, a Action, id uuid.UUID) (string, error) {
	if err := a.check(); err != nil {
		return "", err
	}
	gone := Refused("This auction is already over.")
	auction, err := s.deps.Market.Auctions().
		Where(ant.Eq(&models.Auctions.ID, id), ant.Eq(&models.Auctions.PlayerID, a.PlayerID)).
		Single(ctx)
	if models.IsNotFound(err) {
		return "", gone
	}
	if err != nil {
		return "", err
	}

	err = s.deps.Market.CancelAuction(ctx, auction, func(tx *models.DB, refunded *models.AuctionBid) error {
		data := map[string]any{"what": "cancel_auction", "type": auction.Card.CardType}
		if refunded != nil {
			data["refunded"] = refunded.Price
		}
		return a.record(ctx, tx, ledger.KindAdminOther, data,
			ledger.WithCard(auction.CardID), ledger.WithRef(id.String()))
	})
	if errors.Is(err, market.ErrAuctionGone) {
		return "", gone
	}
	if err != nil {
		return "", err
	}

	a.log("cancel_auction", "auction", id)
	return fmt.Sprintf("Cancelled the auction of %s. %s has the card back.", cardName(auction.Card.CardType), auction.OwnedBy.Username), nil
}
