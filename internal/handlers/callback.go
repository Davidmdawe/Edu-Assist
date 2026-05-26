package handlers

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/marketmx/whatsapp-edu/internal/chat"
	"github.com/marketmx/whatsapp-edu/internal/models"
	"github.com/marketmx/whatsapp-edu/internal/whatsapp"
	"gorm.io/gorm"
)

// CallbackHandler accepts events pushed by the upstream WhatsApp messaging service.
// One URL handles every event type — payload.type discriminates between inbound messages,
// delivery/read status updates, and template-status updates.
type CallbackHandler struct {
	DB           *gorm.DB
	Orchestrator *chat.Orchestrator
	SharedSecret string // if non-empty, requests must include matching X-Callback-Secret header
}

// inboundEnvelope mirrors the wrapper the upstream `forwardToExternalSystem` sends.
type inboundEnvelope struct {
	ClientID  string          `json:"client_id"`
	EventTime json.RawMessage `json:"event_time"`
	Payload   json.RawMessage `json:"payload"`
}

type payloadBase struct {
	Type          string `json:"type"`
	PhoneNumberID string `json:"phone_number_id"`
}

type inboundMessagePayload struct {
	Type          string `json:"type"`
	From          string `json:"from"`
	MessageID     string `json:"message_id"`
	PhoneNumberID string `json:"phone_number_id"`
	Body          string `json:"body"`
	ReceivedAt    string `json:"received_at"`
	ContextID     string `json:"context_id"`
}

type statusUpdatePayload struct {
	Type              string `json:"type"`
	MessageID         string `json:"message_id"`
	ProviderMessageID string `json:"provider_message_id"`
	PhoneNumberID     string `json:"phone_number_id"`
	Status            string `json:"status"`
	FailureCode       int    `json:"failure_code"`
	FailureReason     string `json:"failure_reason"`
	ClientReference   string `json:"client_reference"`
}

func (h *CallbackHandler) Receive(c *gin.Context) {
	if h.SharedSecret != "" {
		if got := c.GetHeader("X-Callback-Secret"); got != h.SharedSecret {
			log.Printf("callback: rejected — bad/missing X-Callback-Secret")
			c.Status(http.StatusUnauthorized)
			return
		}
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}

	var env inboundEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		log.Printf("callback: bad envelope JSON: %v", err)
		c.Status(http.StatusBadRequest)
		return
	}

	var base payloadBase
	if err := json.Unmarshal(env.Payload, &base); err != nil {
		log.Printf("callback: bad payload JSON: %v", err)
		// Ack 200 — we don't want the upstream to retry malformed payloads forever.
		c.Status(http.StatusOK)
		return
	}

	switch base.Type {
	case "inbound_message":
		var p inboundMessagePayload
		if err := json.Unmarshal(env.Payload, &p); err != nil {
			log.Printf("callback: inbound_message decode: %v", err)
			c.Status(http.StatusBadRequest)
			return
		}
		go h.processInbound(env.ClientID, p)

	case "status_update":
		var p statusUpdatePayload
		_ = json.Unmarshal(env.Payload, &p)
		h.processStatus(env.ClientID, p)

	case "template_status_update":
		// Not used by this app yet. Ack to keep the upstream queue moving.

	default:
		log.Printf("callback: unhandled payload.type=%s", base.Type)
	}

	c.Status(http.StatusOK)
}

// processInbound is run in a fresh goroutine — the request context dies the moment we return 200.
func (h *CallbackHandler) processInbound(envelopeClientID string, p inboundMessagePayload) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	// Optional cross-check: if the subject for this phone_number_id pins a messaging_client_id,
	// the envelope must match. Prevents another client_id under the same upstream from
	// hijacking a phone number if the upstream ever misroutes.
	if envelopeClientID != "" && p.PhoneNumberID != "" {
		var subj models.Subject
		if err := h.DB.Where("wa_phone_number_id = ?", p.PhoneNumberID).First(&subj).Error; err == nil {
			if pinned := strings.TrimSpace(subj.MessagingClientID); pinned != "" && pinned != envelopeClientID {
				log.Printf("callback: client_id mismatch — envelope=%s subject=%s phone_number_id=%s",
					envelopeClientID, pinned, p.PhoneNumberID)
				return
			}
		}
	}

	if err := h.Orchestrator.Handle(ctx, whatsapp.IncomingMessage{
		From:          p.From,
		WAMessageID:   p.MessageID,
		PhoneNumberID: p.PhoneNumberID,
		Text:          p.Body,
		Timestamp:     p.ReceivedAt,
	}); err != nil {
		log.Printf("callback: orchestrator: %v", err)
	}
}

func (h *CallbackHandler) processStatus(envelopeClientID string, p statusUpdatePayload) {
	id := p.ProviderMessageID
	if id == "" {
		id = p.MessageID
	}
	if id == "" {
		return
	}
	// Best-effort logging for now. To persist statuses, add a `Status` column to models.Message
	// and update it here using wa_message_id = id.
	log.Printf("callback: status_update wamid=%s status=%s reason=%s",
		id, p.Status, p.FailureReason)
}
