package boxes

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
)

// ShelfRow is one row of the shelf: a tier, the held set boxes, or the
// card boxes.
type ShelfRow struct {
	Kind string `json:"kind"`
	// Tier is the box tier the row opens on: a set or card box is a
	// special box.
	Tier  string `json:"tier"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// Banner is a card whose newness boost is running: it is harder to pull
// than its base scarcity says, for now.
type Banner struct {
	CardType string `json:"cardType"`
	Name     string `json:"name"`
}

// Shelf is a player's loot box shelf.
type Shelf struct {
	Rows []ShelfRow `json:"rows"`
	// BulkCount is the classic and rare boxes a bulk open can take.
	BulkCount int      `json:"bulkCount"`
	FreeSlots int      `json:"freeSlots"`
	Banners   []Banner `json:"banners"`
}

// Shelf shows the player's loot box shelf: one row per tier, per held set
// and the card boxes, with the free backpack slots and the running
// newness banners.
func (h *BoxesApiHandler) Shelf(ctx context.Context, _ *struct{}) (*api.Output[Shelf], error) {
	me := session.GetSessionFromContext(ctx).PlayerID
	now := time.Now()

	player, err := h.deps.DB.Players.Where(ant.Eq(&models.Players.ID, me)).Single(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to load your player")
	}
	cardCount, err := h.deps.DB.PlayerCards(me).Count(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to count your cards")
	}
	boxes, err := h.deps.DB.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, me)).All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to fetch your loot boxes")
	}

	free := player.MaxSlots(h.deps.Config.App.BackpackSize) - cardCount - player.BackpackReservedSlots

	return api.OK(Shelf{
		Rows:      shelfRows(boxes),
		BulkCount: bulkCount(boxes),
		FreeSlots: int(max(free, 0)),
		Banners:   banners(now),
	}), nil
}

// shelfRows groups the boxes onto shelf rows in display order: the tiers,
// the held sets by name, then the card boxes. Empty rows are omitted.
func shelfRows(boxes []*models.LootBox) []ShelfRow {
	counts := make(map[lootbox.Kind]int)
	for _, box := range boxes {
		counts[lootbox.KindOf(box)]++
	}

	rows := make([]ShelfRow, 0, len(counts))
	for _, t := range models.LootBoxTypes() {
		if n := counts[lootbox.Kind(t)]; n > 0 {
			rows = append(rows, ShelfRow{Kind: string(t), Tier: string(t), Label: t.Label(), Count: n})
		}
	}

	var sets []string
	for k := range counts {
		if set, ok := strings.CutPrefix(string(k), "set:"); ok {
			sets = append(sets, set)
		}
	}
	sort.Strings(sets)
	for _, set := range sets {
		rows = append(rows, ShelfRow{
			Kind:  "set:" + set,
			Tier:  string(models.LootBoxSpecial),
			Label: set,
			Count: counts[lootbox.Kind("set:"+set)],
		})
	}

	if n := counts[lootbox.KindCard]; n > 0 {
		rows = append(rows, ShelfRow{
			Kind:  string(lootbox.KindCard),
			Tier:  string(models.LootBoxSpecial),
			Label: string(lootbox.KindCard),
			Count: n,
		})
	}

	return rows
}

// bulkCount is the classic and rare boxes a bulk open can take.
func bulkCount(boxes []*models.LootBox) int {
	n := 0
	for _, box := range boxes {
		switch box.Type {
		case models.LootBoxClassic, models.LootBoxRare:
			n++
		}
	}
	return n
}

// banners lists the cards whose newness boost is running at now, sorted
// by name. It is never nil: the Activity reads its length, so an empty
// list must encode as [] and not null.
func banners(now time.Time) []Banner {
	out := []Banner{}
	for _, c := range cards.Cards {
		// The banner advertises what the boxes can drop: an unlootable
		// card has no newness to announce.
		if !c.IsLootable() {
			continue
		}
		if lootbox.EffectiveScarcity(c, now) > c.BaseScarcity() {
			out = append(out, Banner{CardType: c.ID, Name: c.Name})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// LandingOutput says whether the Activity landed from a /open.
type LandingOutput struct {
	Land bool `json:"land"`
}

// LaunchInput names the Activity instance asking where to land.
type LaunchInput struct {
	Instance string `query:"instance" maxLength:"64"`
}

// Intent says whether a /open launched this instance: it answers true once
// per launch.
func (h *BoxesApiHandler) Intent(ctx context.Context, in *LaunchInput) (*api.Output[LandingOutput], error) {
	me := session.GetSessionFromContext(ctx).PlayerID

	launch, err := h.deps.DB.TakeLaunch(ctx, in.Instance, me, models.LaunchBoxes)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to read where to land")
	}
	return api.OK(LandingOutput{Land: launch != nil}), nil
}
