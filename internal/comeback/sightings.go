package comeback

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Sightings notes which servers have players, and which are alive at all.
// It knows servers, never who was seen there. A nil Sightings notes nothing.
type Sightings struct {
	db *models.DB

	// playing holds the servers already noted by this process, so a busy
	// server costs one write and not one per message.
	playing sync.Map
	// chatting holds the servers with a message since the bot started. It
	// stays in memory: nothing is stored about the messages of people
	// without an account.
	chatting sync.Map
}

// NewSightings notes servers in db.
func NewSightings(db *models.DB) *Sightings {
	return &Sightings{db: db}
}

// Playing notes that someone uses the bot in the server: it needs no post,
// or the post it got worked.
func (s *Sightings) Playing(ctx context.Context, guildID string) {
	if s == nil {
		return
	}
	if _, known := s.playing.LoadOrStore(guildID, struct{}{}); known {
		return
	}
	if err := s.notePlaying(ctx, guildID); err != nil {
		s.playing.Delete(guildID)
		slog.Error("could not note a playing server", "err", err, "guild_id", guildID)
	}
}

// notePlaying stamps the server unless it already is: the first sighting is
// the one kept.
func (s *Sightings) notePlaying(ctx context.Context, guildID string) error {
	if err := ensure(ctx, s.db, guildID); err != nil {
		return err
	}
	now := time.Now()
	_, err := s.db.ComebackGuilds.
		Where(ant.Eq(&models.ComebackGuilds.GuildID, guildID), ant.IsNull(&models.ComebackGuilds.PlayingSince)).
		Update(ctx, ant.Set(&models.ComebackGuilds.PlayingSince, &now))
	return err
}

// Chatting notes that people talk in the server: its post goes out before
// those of silent servers, where nobody would read it.
func (s *Sightings) Chatting(guildID string) {
	if s != nil {
		s.chatting.Store(guildID, struct{}{})
	}
}

func (s *Sightings) isChatting(guildID string) bool {
	if s == nil {
		return false
	}
	_, ok := s.chatting.Load(guildID)
	return ok
}

// ensure creates the server's row when it has none.
func ensure(ctx context.Context, db *models.DB, guildID string) error {
	_, err := db.ComebackGuilds.Upsert(ctx, &models.ComebackGuild{GuildID: guildID},
		ant.OnConflict(&models.ComebackGuilds.GuildID).DoNothing())
	return err
}
