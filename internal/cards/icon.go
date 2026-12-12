package cards

import "net/url"

func IconURI(base string, cardType string) string {
	uri, _ := url.JoinPath(base, MustGetImageURI(cardType, "icon", "webp"))
	return uri
}
