package dungeons

import (
	"net/url"

	"uuid"
)

// dungeonURL is the page playing dungeon id: the game reads its id from the
// dungeonId query parameter.
func dungeonURL(baseURI string, id uuid.UUID) (string, error) {
	u, err := url.Parse(baseURI)
	if err != nil {
		return "", err
	}
	u = u.JoinPath("/dungeons/")
	u.RawQuery = url.Values{"dungeonId": {id.String()}}.Encode()
	return u.String(), nil
}
