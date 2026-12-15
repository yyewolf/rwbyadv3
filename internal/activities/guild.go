package activities

import (
	"context"
	"errors"
	"strings"
)

// ErrForeignInstance is returned by GuildOf when the player is not among the
// Activity instance's users.
var ErrForeignInstance = errors.New("activities: the player is not in this activity instance")

// ErrNoInstanceClient is returned by GuildOf when no instance client is
// configured to ask Discord with.
var ErrNoInstanceClient = errors.New("activities: no activity instance client configured")

// GuildOf resolves the Activity instance's guild ("" for a DM) after checking
// the player is among its users. In dev mode, an instance id of the shape
// dev-<guildID> names the guild directly, and dev means a DM: the local
// browser has no real Activity instance to ask Discord about. The arena hub
// and the Activity settings screen both resolve their guild this way.
func GuildOf(ctx context.Context, instances *Client, instanceID, playerID string, dev bool) (string, error) {
	// A dev run names its guild directly: the local browser has no real
	// Activity instance to ask Discord about.
	if dev {
		if instanceID == "dev" {
			return "", nil // a dev browser without ?guild=: practice only
		}
		if guild, ok := strings.CutPrefix(instanceID, "dev-"); ok && guild != "" {
			return guild, nil
		}
	}
	if instances == nil {
		return "", ErrNoInstanceClient
	}

	inst, err := instances.Instance(ctx, instanceID)
	if err != nil {
		return "", err
	}
	if !inst.Has(playerID) {
		return "", ErrForeignInstance
	}
	return inst.GuildID, nil
}
