package topgg

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// maxSkew is how far a signature's timestamp may be from now, either way,
// as top.gg's own example allows.
const maxSkew = 5 * time.Minute

// verifySignature checks top.gg's v1 `x-topgg-signature` header,
// `t=<unix seconds>,v1=<hex>`, where v1 is the HMAC-SHA256 of `<t>.<body>`
// keyed with the whole `whs_` secret. An empty secret rejects everything, so a
// missing configuration cannot let forged votes through.
func verifySignature(secret, header string, body []byte, now time.Time) error {
	if secret == "" {
		return errors.New("no webhook secret configured")
	}

	var ts, sig string
	for part := range strings.SplitSeq(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			sig = v
		}
	}
	if ts == "" || sig == "" {
		return errors.New("malformed signature header")
	}

	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return errors.New("malformed signature timestamp")
	}
	if d := now.Sub(time.Unix(unix, 0)); d > maxSkew || d < -maxSkew {
		return errors.New("signature timestamp out of range")
	}

	got, err := hex.DecodeString(sig)
	if err != nil {
		return errors.New("malformed signature")
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	if !hmac.Equal(got, mac.Sum(nil)) {
		return errors.New("signature mismatch")
	}

	return nil
}
