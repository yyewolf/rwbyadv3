package duels

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"uuid"
)

// The messages the Activity client receives for a duel. The builders are
// pure: the live hub relays their bytes as they are.

type statusJSON struct {
	Name     string `json:"name"`
	Strength int    `json:"strength"`
	Turns    int    `json:"turns"`
	Stat     string `json:"stat"`
}

// moveJSON is static card data: the names and clash types of a fighter's
// moves, so a viewer can label what the other side played.
type moveJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Clash string `json:"clash"`
}

type fighterJSON struct {
	Name      string         `json:"name"`
	Card      string         `json:"card"`
	Rarity    int            `json:"rarity"`
	Level     int64          `json:"level"`
	HP        int            `json:"hp"`
	MHP       int            `json:"mhp"`
	Aura      int            `json:"aura"`
	MaxA      int            `json:"maxa"`
	Statuses  []statusJSON   `json:"statuses"`
	Resources map[string]int `json:"resources"`
	Moves     []moveJSON     `json:"moves"`
}

type choiceJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Clash  string `json:"clash"`
	Power  int    `json:"power"`
	CD     int    `json:"cd"`
	Cost   int    `json:"cost"`
	Legal  bool   `json:"legal"`
	Reason string `json:"reason"`
}

type stateJSON struct {
	T        string         `json:"t"`
	Turn     int            `json:"turn"`
	Deadline int64          `json:"deadline"`
	Status   string         `json:"status"`
	Side     int            `json:"side"`
	Fighters [2]fighterJSON `json:"fighters"`
	Locked   [2]bool        `json:"locked"`
	Choices  []choiceJSON   `json:"choices"`
	Watching int            `json:"watching"`
	// ClashBonus is the damage bonus of a clash winner, in percent.
	ClashBonus int `json:"clashBonus"`
}

type eventJSON struct {
	K   string `json:"k"`
	A   int    `json:"a"`
	Tg  int    `json:"tg"`
	Atk string `json:"atk"`
	St  string `json:"st"`
	Src string `json:"src"`
	Txt string `json:"txt"`
	Amt int    `json:"amt"`
	AD  int    `json:"ad"`
	HD  int    `json:"hd"`
}

type turnJSON struct {
	T      string      `json:"t"`
	N      int         `json:"n"`
	Events []eventJSON `json:"events"`
}

type bigHitJSON struct {
	Side   int    `json:"side"`
	Attack string `json:"attack"`
	Amount int    `json:"amount"`
}

type recapJSON struct {
	Clashes [2]int     `json:"clashes"`
	Damage  [2]int     `json:"damage"`
	Biggest bigHitJSON `json:"biggest"`
	Turns   int        `json:"turns"`
}

type endJSON struct {
	T      string   `json:"t"`
	Winner int      `json:"winner"`
	Reason string   `json:"reason"`
	Notes  []string `json:"notes"`
	// Rewards is what the viewer was paid, absent when it was nothing.
	Rewards *rewardsJSON `json:"rewards,omitempty"`
	Recap   recapJSON    `json:"recap"`
}

type rewardsJSON struct {
	Liens    int64 `json:"liens"`
	CardXP   int64 `json:"cardXp"`
	PlayerXP int64 `json:"playerXp"`
}

// DuelSide is a viewer's side of a duel: 0 or 1 for a fighter, -1 for a
// spectator.
func DuelSide(d *models.Duel, viewer string) int { return int(sideOf(d, viewer)) }

// DuelVersion is a cheap fingerprint of a duel row: turns played, pending
// flags and status. It changes whenever the state a viewer sees does.
func DuelVersion(d *models.Duel) string {
	return fmt.Sprintf("%d:%t:%t:%s", len(d.Choices.V), d.PendingA.V != nil, d.PendingB.V != nil, d.Status)
}

// ViewInput is everything the `state` message needs besides the fight
// itself, so a source other than a duel row can build one: any two fighter
// snapshots, where the viewer sits and what the fight is doing. Side is the
// viewer's side, 0 or 1 for a fighter and -1 for a spectator.
type ViewInput struct {
	Fighters []models.DuelFighter
	Turn     int
	Deadline time.Time
	Status   string
	Side     int
	Locked   [2]bool
	Watching int
}

// StateMessageOf is the `state` message for a ViewInput. Only a fighter of
// an active fight gets its own choices; the other side's pending pick is
// only ever a locked flag.
func StateMessageOf(in ViewInput, f *duel.Fight) []byte {
	msg := stateJSON{
		T:          "duel",
		Turn:       in.Turn,
		Deadline:   in.Deadline.UnixMilli(),
		Status:     in.Status,
		Side:       in.Side,
		Locked:     in.Locked,
		Choices:    []choiceJSON{},
		Watching:   in.Watching,
		ClashBonus: f.ClashBonusPct(),
	}
	for i := 0; i < 2; i++ {
		msg.Fighters[i] = fighterOf(in.Fighters, f, duel.Side(i))
	}
	if in.Side >= 0 && in.Status == "active" && in.Side < len(in.Fighters) {
		msg.Choices = choicesOf(f, duel.Side(in.Side), in.Fighters[in.Side].CardType)
	}
	return mustJSON(msg)
}

// StateMessage is the `state` message for a duel row's viewer.
func StateMessage(d *models.Duel, f *duel.Fight, viewer string, watching int) []byte {
	return StateMessageOf(ViewInput{
		Fighters: d.Fighters.V,
		Turn:     len(d.Choices.V) + 1,
		Deadline: d.TurnDeadline,
		Status:   string(d.Status),
		Side:     DuelSide(d, viewer),
		Locked:   [2]bool{d.PendingA.V != nil, d.PendingB.V != nil},
		Watching: watching,
	}, f)
}

func fighterOf(fighters []models.DuelFighter, f *duel.Fight, s duel.Side) fighterJSON {
	view := f.Snapshot(s)
	out := fighterJSON{
		HP: view.Health, MHP: view.MaxHealth, Aura: view.Aura, MaxA: view.MaxAura,
		Statuses:  []statusJSON{},
		Resources: view.Resources,
	}
	out.Moves = []moveJSON{}
	if int(s) < len(fighters) {
		snap := fighters[s]
		out.Moves = movesOf(snap.CardType)
		out.Name = fighterName(snap)
		out.Card = snap.CardType
		out.Rarity = snap.Rarity
		out.Level = snap.Level
	}
	if out.Resources == nil {
		out.Resources = map[string]int{}
	}
	for _, st := range view.Statuses {
		out.Statuses = append(out.Statuses, statusJSON{Name: st.Name, Strength: st.Strength, Turns: st.Turns, Stat: st.Stat})
	}
	return out
}

// movesOf lists every attack and the semblance of a card by name and clash type.
func movesOf(cardType string) []moveJSON {
	out := []moveJSON{}
	def := cards.Cards[cardType]
	if def == nil {
		return out
	}
	for i := range def.Attacks {
		atk := &def.Attacks[i]
		out = append(out, moveJSON{ID: atk.ID, Name: atk.Name, Clash: duel.ClashType(atk)})
	}
	if sb := def.Semblance; sb != nil {
		out = append(out, moveJSON{ID: choiceSemblance, Name: sb.Name, Clash: cards.ClashNone})
	}
	return out
}

// choicesOf lists every attack and the semblance of a side's card with
// whether it can be picked now and, when not, why.
func choicesOf(f *duel.Fight, s duel.Side, cardType string) []choiceJSON {
	out := []choiceJSON{}
	def := cards.Cards[cardType]
	if def == nil {
		return out
	}
	view := f.Snapshot(s)
	for i := range def.Attacks {
		atk := &def.Attacks[i]
		c := choiceJSON{
			ID: atk.ID, Name: atk.Name, Clash: duel.ClashType(atk), Power: atk.Power,
			CD: f.Cooldown(s, atk.ID), Cost: atk.AuraCost, Legal: true,
		}
		switch {
		case c.CD > 0:
			c.Legal, c.Reason = false, "cooldown"
		case atk.AuraCost > view.Aura:
			c.Legal, c.Reason = false, "aura"
		}
		out = append(out, c)
	}
	if sb := def.Semblance; sb != nil {
		c := choiceJSON{
			ID: choiceSemblance, Name: sb.Name, Clash: cards.ClashNone, Power: sb.Power,
			Cost: sb.AuraCost, Legal: true,
		}
		if sb.AuraCost > view.Aura {
			c.Legal, c.Reason = false, "aura"
		}
		out = append(out, c)
	}
	return out
}

// TurnMessage is the `turn` message of one resolved turn n.
func TurnMessage(n int, events []duel.Event) []byte {
	msg := turnJSON{T: "turn", N: n, Events: make([]eventJSON, 0, len(events))}
	for _, ev := range events {
		msg.Events = append(msg.Events, eventJSON{
			K: string(ev.Kind), A: int(ev.Actor), Tg: int(ev.Target), Atk: ev.Attack, St: ev.Status,
			Src: ev.Source, Txt: ev.Text, Amt: ev.Amount, AD: ev.AuraDamage, HD: ev.HealthDamage,
		})
	}
	return mustJSON(msg)
}

// EndMessageOf is the `end` message of a finished fight from its outcome,
// what it paid the viewer and its recap, so a duel row is not needed to build one.
func EndMessageOf(winner int, reason string, p Payout, r Recap) []byte {
	notes := p.Notes
	if notes == nil {
		notes = []string{}
	}
	var rewards *rewardsJSON
	if p.Liens > 0 || p.CardXP > 0 || p.PlayerXP > 0 {
		rewards = &rewardsJSON{Liens: p.Liens, CardXP: p.CardXP, PlayerXP: p.PlayerXP}
	}
	return mustJSON(endJSON{
		T: "end", Winner: winner, Reason: reason, Notes: notes, Rewards: rewards,
		Recap: recapJSON{
			Clashes: r.ClashesWon, Damage: r.Damage, Turns: r.Turns,
			Biggest: bigHitJSON{Side: r.BiggestHit.Side, Attack: r.BiggestHit.Attack, Amount: r.BiggestHit.Amount},
		},
	})
}

// EndMessage is the `end` message of a finished duel row.
func EndMessage(d *models.Duel, p Payout, r Recap) []byte {
	winner := -1
	if d.WinnerID != nil {
		winner = DuelSide(d, *d.WinnerID)
	}
	reason := ""
	if d.EndReason != nil {
		reason = string(*d.EndReason)
	}
	return EndMessageOf(winner, reason, p, r)
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("duels: marshal view: %v", err)) // the view types always marshal
	}
	return b
}

// Library is the compiled card library the engine fights with.
func (e *Engine) Library() *duel.Library { return e.deps.DuelLib }

// Load reads a duel row.
func (e *Engine) Load(ctx context.Context, id uuid.UUID) (*models.Duel, error) {
	return e.deps.DB.Duels.Find(ctx, id)
}

// ActiveInChannel lists the active duels whose message is in the channel.
func (e *Engine) ActiveInChannel(ctx context.Context, channelID string) ([]*models.Duel, error) {
	return e.deps.DB.Duels.
		Where(ant.Eq(&models.Duels.Status, models.DuelActive), ant.Eq(&models.Duels.ChannelID, channelID)).
		All(ctx)
}

// FighterNames is both fighters' display names.
func FighterNames(d *models.Duel) [2]string { return fighterNames(d) }
