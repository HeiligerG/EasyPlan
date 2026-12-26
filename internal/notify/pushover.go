// Package notify reminds of the coming payments on the phone.
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// pushoverURL is the address of the message API of Pushover.
	pushoverURL = "https://api.pushover.net/1/messages.json"

	// maxMessage is the number of characters Pushover accepts in a message.
	maxMessage = 1024

	// sendTimeout is the time one message may take.
	sendTimeout = 15 * time.Second
)

// ErrRejected marks a message that Pushover refuses. The same message would
// be refused again, for example because of a wrong key.
var ErrRejected = errors.New("pushover rejects the message")

// Message is one message to the phone.
type Message struct {
	Title string
	Text  string
	// Quiet delivers the message without a sound and without a vibration.
	Quiet bool
}

// Pushover sends messages with the service of the same name.
type Pushover struct {
	// Token is the key of the application.
	Token string
	// User is the key of the user or of a group.
	User string

	// url replaces the address of the API in the tests.
	url string
}

// Send delivers one message.
//
// The keys travel in the body, so they never show up in an error or a log.
func (p Pushover) Send(ctx context.Context, message Message) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	address := p.url
	if address == "" {
		address = pushoverURL
	}
	form := url.Values{"token": {p.Token}, "user": {p.User}, "title": {message.Title}, "message": {message.Text}}
	if message.Quiet {
		form.Set("priority", "-1")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("cannot build the request for pushover: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{
		// A redirect could carry the keys to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach pushover: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return nil
	}
	var answer struct {
		Errors []string `json:"errors"`
	}
	// The status decides, the body only explains it.
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&answer)
	reason := strings.Join(answer.Errors, ", ")
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return fmt.Errorf("%w: status %d: %s", ErrRejected, resp.StatusCode, reason)
	}
	return fmt.Errorf("pushover answers with the status %d: %s", resp.StatusCode, reason)
}
