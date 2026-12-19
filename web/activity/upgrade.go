package activity

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/buffs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/trades"
	"github.com/yyewolf/rwbyadv3/internal/upgrade"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// registerUpgrade adds the Forge endpoints: the entry state of a card,
// starting a session over it, pushing or banking that session, and buying
// the card's next Dust buff, with the same rules and refusals as the
// minigame's engine and the /buff command.
func (h *Handler) registerUpgrade(g huma.API, requireAuth func(*huma.Operation)) {
	huma.Get(g, "/upgrade/{card}", h.upgradeState, requireAuth)
	huma.Post(g, "/upgrade/{card}/start", h.upgradeStart, requireAuth)
	huma.Post(g, "/upgrade/{card}/buff", h.upgradeBuff, requireAuth)
	huma.Post(g, "/upgrade/session/{session}/push", h.upgradePush, requireAuth)
	huma.Post(g, "/upgrade/session/{session}/bank", h.upgradeBank, requireAuth)
}

// upgradeSession is the player's open session as the Forge shows it: the
// EV numbers as decimals, the next push's odds and the idle deadline.
type upgradeSession struct {
	ID       string  `json:"id"`
	CardID   string  `json:"cardId"`
	CardName string  `json:"cardName"`
	StartEV  float64 `json:"startEv"`
	Unbanked float64 `json:"unbanked"`
	Pushes   int     `json:"pushes"`
	NextOdds float64 `json:"nextOdds"`
	Fee      int64   `json:"fee"`
	// ExpiresAt is when an idle session auto-banks, in RFC 3339.
	ExpiresAt string `json:"expiresAt"`
}

// upgradeState is the Forge's whole answer for one card: the card, what
// starting costs and its first push's odds, the wallet, why start is
// refused, the stats the card has now and would have once the open
// session's pile is banked, the player's open session on any card, and
// where the card's Dust buffs stand.
type upgradeState struct {
	Card activityCard `json:"card"`
	// EVCenti is the centi-EV this state was built at: the start call
	// echoes it back, so the fee is pinned to the price shown.
	EVCenti   int     `json:"evCenti"`
	Cap       int     `json:"cap"`
	Fee       int64   `json:"fee"`
	FirstOdds float64 `json:"firstOdds"`
	Liens     int64   `json:"liens"`
	// Buffs is how many buffs the card carries, up to MaxBuffs, with the
	// price of the next one in Dust and the stats one more buff would
	// give. BuffCost and StatsBuffed are nil at the cap, where no next
	// buff exists. Dust is the player's balance.
	Buffs       int            `json:"buffs"`
	MaxBuffs    int            `json:"maxBuffs"`
	BuffCost    *int64         `json:"buffCost"`
	Dust        int64          `json:"dust"`
	StatsBuffed *activityStats `json:"statsBuffed"`
	// Refusal explains why Start is impossible, nil when it is not.
	Refusal     *string         `json:"refusal"`
	StatsNow    activityStats   `json:"statsNow"`
	StatsBanked *activityStats  `json:"statsBanked"`
	Session     *upgradeSession `json:"session"`
}

// upgradePushResult is what one push did, with the Forge's state after it.
type upgradePushResult struct {
	// Step is hit, miss, capped (a hit that reached the cap and auto-banked)
	// or expired (the session went idle and banked by itself).
	Step   string       `json:"step"`
	Gained float64      `json:"gained"`
	Big    bool         `json:"big"`
	Lost   float64      `json:"lost"`
	Banked float64      `json:"banked"`
	State  upgradeState `json:"state"`
}

// upgradeBankResult is what a bank applied, with the Forge's state after it.
type upgradeBankResult struct {
	Banked float64      `json:"banked"`
	State  upgradeState `json:"state"`
}

type upgradeCardInput struct {
	Card string `path:"card" format:"uuid"`
}

type upgradeStartInput struct {
	Card string `path:"card" format:"uuid"`
	Body struct {
		// EVCenti is the centi-EV the screen showed the fee at: the engine
		// refuses when the card's EV, and so the price, moved since.
		EVCenti int `json:"evCenti"`
	}
}

type upgradeSessionInput struct {
	Session string `path:"session" format:"uuid"`
}

type upgradeBuffInput struct {
	Card string `path:"card" format:"uuid"`
	Body struct {
		// ExpectedBuffs is the buff count the Forge drew its price at: a
		// card that moved since refuses, so nobody pays a stale price.
		ExpectedBuffs int `json:"expectedBuffs"`
	}
}

type upgradeStateOutput struct {
	Body upgradeState
}

type upgradePushOutput struct {
	Body upgradePushResult
}

type upgradeBankOutput struct {
	Body upgradeBankResult
}

// upgradeState answers the Forge's state of one of the player's cards.
func (h *Handler) upgradeState(ctx context.Context, in *upgradeCardInput) (*upgradeStateOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID

	card, err := h.ownedCard(ctx, playerID, in.Card)
	if err != nil {
		return nil, err
	}

	state, err := h.forgeState(ctx, playerID, card)
	if err != nil {
		return nil, err
	}
	return &upgradeStateOutput{Body: *state}, nil
}

// upgradeStart takes the entry fee and opens the session, and answers the
// Forge's state after it.
func (h *Handler) upgradeStart(ctx context.Context, in *upgradeStartInput) (*upgradeStateOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID

	cardID, err := uuid.Parse(in.Card)
	if err != nil {
		return nil, api.BadRequest("that is not a card id")
	}

	if _, err := h.upgrade.StartAt(ctx, playerID, cardID, in.Body.EVCenti); err != nil {
		if e := upgradeRefusal(err); e != nil {
			return nil, e
		}
		slog.Error("activity upgrade: the start failed", "err", err, "card", cardID)
		return nil, api.InternalError("could not start the upgrade")
	}

	card, err := models.WithCardDetails(h.deps.DB.Cards.Where(ant.Eq(&models.Cards.ID, cardID))).Single(ctx)
	if err != nil {
		slog.Error("activity upgrade: could not load the card", "err", err, "card", cardID)
		return nil, api.InternalError("could not load the card")
	}

	state, err := h.forgeState(ctx, playerID, card)
	if err != nil {
		return nil, err
	}
	return &upgradeStateOutput{Body: *state}, nil
}

// buffRefusal maps a buff refusal to the Activity's error answer: the same
// statuses the upgrade refusals use for the same situations, with the buff
// rules' own sentences. Nil when the error is a real failure instead.
func buffRefusal(err error) error {
	switch {
	case errors.Is(err, buffs.ErrStale):
		return refused(buffs.ErrStale.Error())
	case errors.Is(err, buffs.ErrNotEnoughDust):
		return refused(buffs.ErrNotEnoughDust.Error())
	case errors.Is(err, buffs.ErrMaxBuffs):
		return refused(buffs.ErrMaxBuffs.Error())
	case errors.Is(err, buffs.ErrCardUnavailable):
		return refused(buffs.ErrCardUnavailable.Error())
	}
	return nil
}

// upgradeBuff takes the price of the card's next buff out of the player's
// Dust, like /buff does, and answers the Forge's state after it.
func (h *Handler) upgradeBuff(ctx context.Context, in *upgradeBuffInput) (*upgradeStateOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID

	cardID, err := uuid.Parse(in.Card)
	if err != nil {
		return nil, api.BadRequest("that is not a card id")
	}

	if _, err := buffs.Apply(ctx, h.deps.DB, playerID, cardID, in.Body.ExpectedBuffs); err != nil {
		if e := buffRefusal(err); e != nil {
			return nil, e
		}
		slog.Error("activity upgrade: the buff failed", "err", err, "card", cardID)
		return nil, api.InternalError("could not buff the card")
	}

	card, err := models.WithCardDetails(h.deps.DB.Cards.Where(ant.Eq(&models.Cards.ID, cardID))).Single(ctx)
	if err != nil {
		slog.Error("activity upgrade: could not load the card", "err", err, "card", cardID)
		return nil, api.InternalError("could not load the card")
	}

	state, err := h.forgeState(ctx, playerID, card)
	if err != nil {
		return nil, err
	}
	return &upgradeStateOutput{Body: *state}, nil
}

// upgradePush rolls one push on the session the Forge names.
func (h *Handler) upgradePush(ctx context.Context, in *upgradeSessionInput) (*upgradePushOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID

	sessionID, err := uuid.Parse(in.Session)
	if err != nil {
		return nil, api.BadRequest("that is not a session id")
	}

	out, err := h.upgrade.Push(ctx, playerID, sessionID)
	if err != nil {
		if e := upgradeRefusal(err); e != nil {
			return nil, e
		}
		slog.Error("activity upgrade: the push failed", "err", err, "session", sessionID)
		return nil, api.InternalError("could not push")
	}

	state, err := h.sessionState(ctx, playerID, out)
	if err != nil {
		return nil, err
	}
	return &upgradePushOutput{Body: upgradePushResult{
		Step:   upgradeStep(out),
		Gained: evOf(out.Gained),
		Big:    out.Big,
		Lost:   evOf(out.Lost),
		Banked: evOf(out.Banked),
		State:  *state,
	}}, nil
}

// upgradeBank applies the session's pile to its card.
func (h *Handler) upgradeBank(ctx context.Context, in *upgradeSessionInput) (*upgradeBankOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID

	sessionID, err := uuid.Parse(in.Session)
	if err != nil {
		return nil, api.BadRequest("that is not a session id")
	}

	out, err := h.upgrade.Bank(ctx, playerID, sessionID)
	if err != nil {
		if e := upgradeRefusal(err); e != nil {
			return nil, e
		}
		slog.Error("activity upgrade: the bank failed", "err", err, "session", sessionID)
		return nil, api.InternalError("could not bank")
	}

	state, err := h.sessionState(ctx, playerID, out)
	if err != nil {
		return nil, err
	}
	return &upgradeBankOutput{Body: upgradeBankResult{
		Banked: evOf(out.Banked),
		State:  *state,
	}}, nil
}

// evOf renders a centi-EV amount as the decimal the wire carries.
func evOf(centi int) float64 { return float64(centi) / 100 }

// upgradeStep names what one push did, as the Forge switches on it.
func upgradeStep(out *upgrade.Outcome) string {
	switch {
	case out.Expired:
		return "expired"
	case out.Step == upgrade.StepMiss:
		return "miss"
	case out.Step == upgrade.StepCapped:
		return "capped"
	}
	return "hit"
}

// upgradeRefusal maps an engine refusal to the Activity's error answer: the
// same sentence the chat refusals gave, with the status the page switches
// on. Nil when the error is a real failure instead.
func upgradeRefusal(err error) error {
	switch {
	case errors.Is(err, upgrade.ErrWrongPlayer):
		return api.Forbidden("This isn't your upgrade.")
	case errors.Is(err, upgrade.ErrSessionOpen):
		return refused("Finish your current upgrade first.")
	case errors.Is(err, upgrade.ErrPriceChanged):
		return refused("The price changed. Try again.")
	case errors.Is(err, upgrade.ErrSessionClosed):
		return refused("This upgrade is over.")
	case errors.Is(err, upgrade.ErrCardMaxed):
		return refused("This card is maxed.")
	case errors.Is(err, upgrade.ErrNotEnoughLiens):
		return refused("Not enough liens.")
	case errors.Is(err, upgrade.ErrCardUnavailable):
		return refused("This card is listed, on a mission or in a trade.")
	}
	return nil
}

// forgeState builds the Forge's answer for a card already loaded with its
// details: the wallet, why Start is refused and the player's open session
// on any card, with what banking it would do to this one.
func (h *Handler) forgeState(ctx context.Context, playerID string, card *models.Card) (*upgradeState, error) {
	player, err := h.deps.DB.Players.Where(ant.Eq(&models.Players.ID, playerID)).Single(ctx)
	if err != nil {
		slog.Error("activity upgrade: could not load the player", "err", err)
		return nil, api.InternalError("could not load the player")
	}

	session, sessionCard, err := h.openSession(ctx, playerID)
	if err != nil {
		return nil, err
	}

	out := &upgradeState{
		EVCenti:   card.EffortValue,
		Cap:       upgrade.EVCap / 100,
		Fee:       upgrade.Fee(card.EffortValue),
		FirstOdds: upgrade.HitChance(card.EffortValue, 0),
		Liens:     player.Liens,
		Buffs:     card.Buffs,
		MaxBuffs:  buffs.MaxBuffs,
		Dust:      player.Dust,
	}
	out.Card = cardView(card, 0, false)
	out.StatsNow = out.Card.Stats
	// The next buff's price and what one more buff would do to the stats,
	// computed with the same helpers as the card's current ones. Both stay
	// nil at the cap, where the card has no next buff to buy.
	if price, ok := buffs.Cost(card.Buffs); ok {
		out.BuffCost = &price
		buffed := *card
		buffed.Buffs++
		promised := statsOf(&buffed)
		out.StatsBuffed = &promised
	}
	if session == nil {
		out.Refusal = h.startRefusal(ctx, player, card)
	} else {
		out.Session = sessionView(session, sessionCard)
		if session.CardID == card.ID {
			banked := bankedStats(card, session)
			out.StatsBanked = &banked
		}
	}
	return out, nil
}

// sessionState is the Forge's state after an interaction on a session: it
// shows the session's card, owned or not, so the answer of a bank on a card
// that moved still stands.
func (h *Handler) sessionState(ctx context.Context, playerID string, out *upgrade.Outcome) (*upgradeState, error) {
	card, err := models.WithCardDetails(h.deps.DB.Cards.
		Where(ant.Eq(&models.Cards.ID, out.Session.CardID))).Single(ctx)
	if err != nil {
		if !models.IsNotFound(err) {
			slog.Error("activity upgrade: could not load the session's card", "err", err)
			return nil, api.InternalError("could not load the card")
		}
		card = &models.Card{ID: out.Session.CardID}
	}
	return h.forgeState(ctx, playerID, card)
}

// openSession is the player's open upgrade session and its card, both nil
// without one. A card that is gone leaves the session nameless.
func (h *Handler) openSession(ctx context.Context, playerID string) (*models.CardUpgradeSession, *models.Card, error) {
	session, err := h.deps.DB.CardUpgradeSessions.Where(
		ant.Eq(&models.CardUpgradeSessions.PlayerID, playerID),
		ant.Eq(&models.CardUpgradeSessions.Status, models.UpgradeOpen),
	).First(ctx)
	if models.IsNotFound(err) {
		return nil, nil, nil
	}
	if err != nil {
		slog.Error("activity upgrade: could not load the session", "err", err)
		return nil, nil, api.InternalError("could not load the session")
	}

	card, err := models.WithCardDetails(h.deps.DB.Cards.Where(ant.Eq(&models.Cards.ID, session.CardID))).Single(ctx)
	if models.IsNotFound(err) {
		return session, nil, nil
	}
	if err != nil {
		slog.Error("activity upgrade: could not load the session's card", "err", err)
		return nil, nil, api.InternalError("could not load the session")
	}
	return session, card, nil
}

// sessionView maps an open session and its card to the wire shape.
func sessionView(s *models.CardUpgradeSession, card *models.Card) *upgradeSession {
	return &upgradeSession{
		ID:        s.ID.String(),
		CardID:    s.CardID.String(),
		CardName:  cardName(card),
		StartEV:   evOf(s.StartEV),
		Unbanked:  evOf(s.Unbanked),
		Pushes:    s.Pushes,
		NextOdds:  upgrade.HitChance(s.StartEV+s.Unbanked, s.Pushes),
		Fee:       s.Fee,
		ExpiresAt: s.ExpiresAt.UTC().Format(time.RFC3339),
	}
}

// cardName is what to call a card: its definition's name, its type's, or
// its type id, whichever is known.
func cardName(c *models.Card) string {
	if c == nil {
		return ""
	}
	if def := c.Primitive(); def != nil {
		return def.Name
	}
	if c.Type != nil {
		return c.Type.Name
	}
	return c.CardType
}

// bankedStats is what the card's stats become once the session's pile is
// banked onto it, computed with the real formula.
func bankedStats(c *models.Card, s *models.CardUpgradeSession) activityStats {
	with := *c
	with.EffortValue += s.Unbanked
	return statsOf(&with)
}

// statsOf maps a card's computed stats to the wire shape, zero when the
// card's definition is unknown.
func statsOf(c *models.Card) activityStats {
	if c.Primitive() == nil {
		return activityStats{}
	}
	s := c.ComputedStats()
	return activityStats{Health: s.Health, Aura: s.Aura, Armor: s.Armor, Damage: s.Damage, Healing: s.Healing, Speed: s.Speed}
}

// startRefusal is why the Forge's Start button is disabled, nil when it is
// not: the same sentences the chat refusals give. A card the player does
// not own never gets this far; the state endpoint refuses it first.
func (h *Handler) startRefusal(ctx context.Context, player *models.Player, card *models.Card) *string {
	inTrade, err := trades.CardInOpenTrade(ctx, h.deps.DB, player.ID, card.ID, h.upgrade.Now())
	if err != nil {
		slog.Error("activity upgrade: could not check the card's trades", "err", err)
	} else if inTrade || !card.Available {
		return refusedCopy("This card is listed, on a mission or in a trade.")
	}
	if card.EffortValue >= upgrade.EVCap {
		return refusedCopy("This card is maxed.")
	}
	if player.Liens < upgrade.Fee(card.EffortValue) {
		return refusedCopy("Not enough liens.")
	}
	return nil
}

// refusedCopy points at a refusal sentence, so a nil refusal is distinct
// from a refusal of "".
func refusedCopy(message string) *string { return &message }
