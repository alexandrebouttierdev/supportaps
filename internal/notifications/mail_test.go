package notifications

import (
	"bufio"
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
)

func TestSMTPMessageAlternatives(t *testing.T) {
	var output bytes.Buffer
	mailer := Mailer{sender: "support@example.org", senderName: "Équipe support", replyTo: "aide@example.org"}
	item := queued{Recipient: "client@example.org", Subject: "Réponse"}
	body := []byte("Message <script>\nhttps://support.example.org/tickets/42\n")
	if err := mailer.writeMessage(&output, item, body); err != nil {
		t.Fatal(err)
	}
	message, err := mail.ReadMessage(bufio.NewReader(&output))
	if err != nil {
		t.Fatal(err)
	}
	media, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil || media != "multipart/alternative" || message.Header.Get("Reply-To") != mailer.replyTo {
		t.Fatal(media, err)
	}
	reader := multipart.NewReader(message.Body, params["boundary"])
	plain, err := reader.NextRawPart()
	if err != nil || !strings.HasPrefix(plain.Header.Get("Content-Type"), "text/plain") {
		t.Fatal(err)
	}
	text, err := io.ReadAll(quotedprintable.NewReader(plain))
	if err != nil || !strings.Contains(string(text), "https://support.example.org/tickets/42") {
		t.Fatal(err)
	}
	html, err := reader.NextRawPart()
	if err != nil || !strings.HasPrefix(html.Header.Get("Content-Type"), "text/html") {
		t.Fatal(err)
	}
	markup, err := io.ReadAll(quotedprintable.NewReader(html))
	if err != nil || !bytes.Contains(markup, []byte("&lt;script&gt;")) || bytes.Contains(markup, []byte("<script>")) {
		t.Fatal(err, "le message HTML n’est pas échappé")
	}
}
