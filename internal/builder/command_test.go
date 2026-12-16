package builder

import (
	"testing"

	"github.com/disgoorg/disgo/discord"
)

func TestGetSubCommandsWalksGroups(t *testing.T) {
	cmd := Command{Create: discord.SlashCommandCreate{
		Name: "market",
		Options: []discord.ApplicationCommandOption{
			&discord.ApplicationCommandOptionSubCommand{Name: "link"},
			&discord.ApplicationCommandOptionSubCommandGroup{
				Name: "listings",
				Options: []discord.ApplicationCommandOptionSubCommand{
					{Name: "add"},
					{Name: "view"},
				},
			},
		},
	}}

	var got []string
	for _, sub := range cmd.GetSubCommands() {
		got = append(got, sub.Prefix+" "+sub.Name)
	}

	want := []string{"market link", "market listings add", "market listings view"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %v, want %v", got, want)
		}
	}
}
