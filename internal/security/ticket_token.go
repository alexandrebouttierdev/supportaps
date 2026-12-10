package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

// TicketToken lie une autorisation de réponse à un secret et à un ticket précis.
func TicketToken(secret, audience, ticketID string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("supportops/ticket-reply/v1\x00" + audience + "\x00" + ticketID))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// VerifyTicketToken compare les jetons sans comparaison de contenu à arrêt anticipé.
func VerifyTicketToken(secret, audience, ticketID, provided string) bool {
	if len(secret) != 43 || len(provided) != 43 || ticketID == "" {
		return false
	}
	return hmac.Equal([]byte(TicketToken(secret, audience, ticketID)), []byte(provided))
}
