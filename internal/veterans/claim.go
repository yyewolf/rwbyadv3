package veterans

import (
	"context"
	"errors"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Claim awards a veteran their welcome-back pack inside the transaction tx:
// the veteran badge, one special box of their set, PackRare rare and
// PackClassic classic boxes, and PackLiens Ⱡ — exactly once per Discord id.
// It returns what was claimed, or nil nil when there is no row, the pack is
// already claimed or the import is older than ClaimWindow: that row is
// treated as absent and stays for the periodic job to purge. The caller
// must claim for a Discord id that has a player: /begin just created
// theirs, and the periodic job checks first — otherwise the badge's foreign
// key refuses the claim and the transaction rolls back.
func Claim(ctx context.Context, tx *models.DB, discordID string, cs map[string]*cards.Card, now time.Time) (*Claimed, error) {
	// Lock the row so /begin and the periodic job cannot both claim it:
	// the loser waits for this transaction, then sees the stamp.
	row, err := tx.Veterans.
		Where(ant.Eq(&models.Veterans.DiscordID, discordID)).
		ForUpdate().
		Single(ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if row.ClaimedAt != nil {
		return nil, nil
	}
	if row.ImportedAt.Before(now.Add(-ClaimWindow)) {
		return nil, nil
	}

	return grantPack(ctx, tx, ledger.SourceVeteran, discordID, setID(row), cardName(row), cs, now)
}

// ErrClaimed is Give refusing a second pack.
var ErrClaimed = errors.New("veterans: the pack is already claimed")

// Give grants the pack by hand to a player the import missed, or whose
// import expired, inside the transaction tx. set picks the special box's
// team; "" keeps the imported one, or the first main set without an import.
// The player ends up on the veterans list as claimed, so no later import
// pays them twice. It returns ErrClaimed when they already had the pack,
// unless again is set.
func Give(ctx context.Context, tx *models.DB, src ledger.Source, discordID, set string, again bool, cs map[string]*cards.Card, now time.Time) (*Claimed, error) {
	// A row to lock, so two gives at once cannot both be the first.
	if _, err := tx.Veterans.Upsert(ctx,
		&models.Veteran{DiscordID: discordID, ImportedAt: now},
		ant.OnConflict(&models.Veterans.DiscordID).DoNothing(),
	); err != nil {
		return nil, err
	}
	row, err := tx.Veterans.
		Where(ant.Eq(&models.Veterans.DiscordID, discordID)).
		ForUpdate().
		Single(ctx)
	if err != nil {
		return nil, err
	}
	if row.ClaimedAt != nil && !again {
		return nil, ErrClaimed
	}

	own, name := setID(row), cardName(row)
	if set != "" && set != own {
		own, name = set, ""
	}
	if own == "" {
		own = MainSets[0]
	}
	return grantPack(ctx, tx, src, discordID, own, name, cs, now)
}

// grantPack writes the pack and stamps the locked veterans row claimed. It
// is the badge first, then the pack, then the stamp, all inside tx, so a
// failure anywhere grants nothing at all.
func grantPack(ctx context.Context, tx *models.DB, src ledger.Source, discordID, set, name string, cs map[string]*cards.Card, now time.Time) (*Claimed, error) {
	if _, err := badges.Award(ctx, tx, src, discordID, "veteran", now); err != nil {
		return nil, err
	}
	if out := releasedSet(set, cs); out != set {
		// The greeting ties the character to their team's box, so a
		// swapped box goes without the name.
		set, name = out, ""
	}
	if err := lootbox.GrantSpecial(ctx, tx, src, discordID, "", set, cs); err != nil {
		return nil, err
	}
	pack := make([]*models.LootBox, 0, PackRare+PackClassic)
	for range PackRare {
		pack = append(pack, &models.LootBox{PlayerID: discordID, Type: models.LootBoxRare})
	}
	for range PackClassic {
		pack = append(pack, &models.LootBox{PlayerID: discordID, Type: models.LootBoxClassic})
	}
	if err := tx.LootBoxes.Insert(ctx, pack...); err != nil {
		return nil, err
	}
	boxEvents := make([]ledger.Event, 0, len(pack))
	for _, b := range pack {
		boxEvents = append(boxEvents, ledger.Event{
			Kind:     ledger.KindBoxGiven,
			Source:   src,
			PlayerID: discordID,
			Data:     map[string]any{"box": string(b.Type)},
		})
	}
	if err := ledger.Record(ctx, tx, boxEvents...); err != nil {
		return nil, err
	}
	if err := ledger.Liens(ctx, tx, discordID, PackLiens, src); err != nil {
		return nil, err
	}
	if _, err := tx.Veterans.
		Where(ant.Eq(&models.Veterans.DiscordID, discordID)).
		Update(ctx,
			ant.Set(&models.Veterans.ClaimedAt, &now),
			ant.Set(&models.Veterans.SetID, nil),
			ant.Set(&models.Veterans.CardName, nil),
		); err != nil {
		return nil, err
	}

	return &Claimed{SetID: set, CardName: name}, nil
}

// releasedSet is the set a veteran's box rolls from: their own, or the
// first main set that is out when theirs is still held back. A box for a
// set with nothing lootable is refused, which would take the whole claim
// down with it, and /begin too. With no main set out it returns theirs, so
// the refusal stays loud.
func releasedSet(set string, cs map[string]*cards.Card) string {
	if set == "" {
		return set
	}
	out := lootbox.Sets(cs)
	if out[set] >= 2 {
		return set
	}
	for _, s := range MainSets {
		if out[s] >= 2 {
			return s
		}
	}
	return set
}

// setID reads a row's set, empty when the row carries none — GrantSpecial
// then grants a box for any card. Real rows always carry a main set: the
// import refuses anything else.
func setID(row *models.Veteran) string {
	if row.SetID == nil {
		return ""
	}
	return *row.SetID
}

// cardName reads a row's card name, empty when the set was random.
func cardName(row *models.Veteran) string {
	if row.CardName == nil {
		return ""
	}
	return *row.CardName
}
