package cards

import "net/url"

// ArtVersion rides on card art URLs handed to clients (Discord embed
// thumbnails here, the web's getCardIconUri): the CDN once let them keep
// card images for a year under the same URL, so renewed art only reaches
// them under a new one. Keep it in step with ART_VERSION in www/src/lib/card.ts.
const ArtVersion = "2"

// IconURI is the card icon's absolute URL under base, for Discord embeds.
func IconURI(base string, cardType string) string {
	uri, _ := url.JoinPath(base, MustGetImageURI(cardType, "icon", "webp"))
	return uri + "?v=" + ArtVersion
}
