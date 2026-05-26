package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Graph API version for the WhatsApp Cloud endpoint.
const graphVersion = "v22.0"

type Client struct {
	HTTP *http.Client
}

func NewClient() *Client {
	return &Client{HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// SendText sends a plain-text WhatsApp message to `to` using the subject's phone_number_id + access token.
// Returns the WhatsApp message id (wamid) on success.
func (c *Client) SendText(ctx context.Context, phoneNumberID, accessToken, to, body string) (string, error) {
	url := fmt.Sprintf("https://graph.facebook.com/%s/%s/messages", graphVersion, phoneNumberID)
	payload := map[string]any{
		"messaging_product": "whatsapp",
		"to":                to,
		"type":              "text",
		"text":              map[string]any{"body": body},
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("whatsapp send %d: %s", resp.StatusCode, string(respBody))
	}
	var out struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(respBody, &out)
	if len(out.Messages) == 0 {
		return "", nil
	}
	return out.Messages[0].ID, nil
}

// IncomingMessage is a flattened view of a single text message arriving over the webhook.
type IncomingMessage struct {
	From          string // sender phone (no '+')
	WAMessageID   string
	PhoneNumberID string // the recipient business phone number id (which subject)
	Text          string
	Timestamp     string
}

// ParseWebhook walks the WhatsApp Cloud webhook payload and yields the text messages it contains.
// Non-text messages are returned with Text = "" so the caller can choose to ack/ignore.
func ParseWebhook(payload []byte) ([]IncomingMessage, error) {
	var p struct {
		Entry []struct {
			Changes []struct {
				Value struct {
					Metadata struct {
						PhoneNumberID string `json:"phone_number_id"`
					} `json:"metadata"`
					Messages []struct {
						From      string `json:"from"`
						ID        string `json:"id"`
						Timestamp string `json:"timestamp"`
						Type      string `json:"type"`
						Text      struct {
							Body string `json:"body"`
						} `json:"text"`
					} `json:"messages"`
				} `json:"value"`
			} `json:"changes"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil, err
	}
	var out []IncomingMessage
	for _, e := range p.Entry {
		for _, ch := range e.Changes {
			for _, m := range ch.Value.Messages {
				im := IncomingMessage{
					From:          m.From,
					WAMessageID:   m.ID,
					PhoneNumberID: ch.Value.Metadata.PhoneNumberID,
					Timestamp:     m.Timestamp,
				}
				if m.Type == "text" {
					im.Text = m.Text.Body
				}
				out = append(out, im)
			}
		}
	}
	return out, nil
}
