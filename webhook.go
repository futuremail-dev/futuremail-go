package futuremail

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// VerifyWebhook verifies a FutureMail-Signature header over the original body.
// Rejects timestamps outside a five-minute window. Deduplicate event IDs separately.
func VerifyWebhook(secret, header string, body []byte) bool {
	return verifyAt(secret, header, body, time.Now().Unix())
}
func verifyAt(secret, header string, body []byte, now int64) bool {
	stamp, sig, ok := strings.Cut(header, ",v1=")
	if !ok || secret == "" || !strings.HasPrefix(stamp, "t=") || len(sig) != 64 {
		return false
	}
	ts := stamp[2:]
	t, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || t < now-300 || t > now+300 {
		return false
	}
	raw, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return hmac.Equal(raw, mac.Sum(nil))
}
