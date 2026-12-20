package arenas

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestArenaEmbedMentionsActivity: the arena message tells players the fight
// happens in the Activity while it runs, only while it runs, and the Join
// button keeps its label.
func TestArenaEmbedMentionsActivity(t *testing.T) {
	a := &models.Arena{
		GuildID:   snowflake.New(time.Now()).String(),
		BossType:  "beowolf",
		BossLevel: BossLevel,
		MaxHealth: MaxHealth(),
		Status:    models.ArenaActive,
		EndsAt:    time.Now().Add(Duration),
	}

	embed, _ := arenaEmbed(a, false)
	if !strings.Contains(embed.Description, "Press Join to fight in the Activity.") {
		t.Fatalf("embed description = %q, want the Activity line", embed.Description)
	}
	if !strings.Contains(embed.Description, "Ends <t:") {
		t.Fatalf("embed description = %q, want the deadline line", embed.Description)
	}

	row, ok := JoinRow(a).(discord.ActionRowComponent)
	if !ok {
		t.Fatalf("JoinRow = %T, want an ActionRowComponent", JoinRow(a))
	}
	if len(row.Components) != 1 {
		t.Fatalf("%d buttons, want 1", len(row.Components))
	}
	btn, ok := row.Components[0].(discord.ButtonComponent)
	if !ok {
		t.Fatalf("button = %T, want a ButtonComponent", row.Components[0])
	}
	if btn.Label != "Join the fight" {
		t.Fatalf("button label = %q, want %q", btn.Label, "Join the fight")
	}

	// An ended arena no longer invites anyone into the Activity.
	a.Status = models.ArenaWon
	embed, _ = arenaEmbed(a, false)
	if strings.Contains(embed.Description, "Press Join to fight in the Activity.") {
		t.Fatalf("won arena description = %q, want no Activity line", embed.Description)
	}
}

// TestArenaUpdateComponents: an active arena message carries the Join row, an
// ended one an explicit empty list so the button goes away.
func TestArenaUpdateComponents(t *testing.T) {
	a := &models.Arena{
		GuildID:   snowflake.New(time.Now()).String(),
		BossType:  "beowolf",
		BossLevel: BossLevel,
		MaxHealth: MaxHealth(),
		Status:    models.ArenaActive,
		EndsAt:    time.Now().Add(Duration),
	}
	embed, _ := arenaEmbed(a, false)

	active := arenaUpdate(a, embed)
	if active.Components == nil || len(*active.Components) != 1 {
		t.Fatalf("active update components = %v, want the Join row", active.Components)
	}

	a.Status = models.ArenaWon
	body, err := json.Marshal(arenaUpdate(a, embed))
	if err != nil {
		t.Fatal(err)
	}
	// The ended update keeps the card but drops the Join button: under V2
	// the container goes out without rows, still carrying the flag.
	if !strings.Contains(string(body), fmt.Sprintf(`"flags":%d`, discord.MessageFlagIsComponentsV2)) {
		t.Fatalf("ended update = %s, want the IS_COMPONENTS_V2 flag", body)
	}
	if strings.Contains(string(body), `"custom_id"`) {
		t.Fatalf("ended update = %s, want no buttons left", body)
	}
}
