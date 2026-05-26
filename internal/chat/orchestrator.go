package chat

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/marketmx/whatsapp-edu/internal/ai"
	"github.com/marketmx/whatsapp-edu/internal/crypto"
	"github.com/marketmx/whatsapp-edu/internal/models"
	"github.com/marketmx/whatsapp-edu/internal/whatsapp"
	"gorm.io/gorm"
)

// Orchestrator ties an incoming WhatsApp message to: student lookup → AI reply → outbound send → persistence.
type Orchestrator struct {
	DB                 *gorm.DB
	WA                 *whatsapp.Client
	Cipher             *crypto.Cipher
	DefaultClaudeModel string
	DefaultOpenAIModel string
	HistoryLimit       int // number of prior turns to include
}

func New(db *gorm.DB, wa *whatsapp.Client, cipher *crypto.Cipher, defaultClaude, defaultOpenAI string) *Orchestrator {
	return &Orchestrator{
		DB: db, WA: wa, Cipher: cipher,
		DefaultClaudeModel: defaultClaude,
		DefaultOpenAIModel: defaultOpenAI,
		HistoryLimit:       12,
	}
}

// Handle processes a single incoming text message. It is safe to call from the webhook
// handler — long-running work (the AI call + outbound send) is performed inline so we can
// observe failures. For higher throughput, push this onto a worker pool.
func (o *Orchestrator) Handle(ctx context.Context, in whatsapp.IncomingMessage) error {
	if in.PhoneNumberID == "" {
		return errors.New("orchestrator: missing phone_number_id")
	}

	// 1. Resolve the subject by the inbound business phone number id.
	var subject models.Subject
	if err := o.DB.Where("wa_phone_number_id = ?", in.PhoneNumberID).First(&subject).Error; err != nil {
		return errors.New("orchestrator: no subject found for phone_number_id=" + in.PhoneNumberID)
	}

	// 2. Resolve the student — must be enrolled in this subject. Strict access control.
	student, err := o.findEnrolledStudent(subject.ID, subject.SchoolID, in.From)
	if err != nil {
		log.Printf("orchestrator: unknown sender %s for subject %s (id=%d): %v", in.From, subject.Name, subject.ID, err)
		// Don't reply — keeps the bot silent for non-students.
		return nil
	}

	// 3. Get/create conversation.
	conv, err := o.upsertConversation(subject.ID, student.ID)
	if err != nil {
		return err
	}

	// 4. De-dupe: if we've already seen this wa_message_id, skip.
	if in.WAMessageID != "" {
		var n int64
		o.DB.Model(&models.Message{}).Where("wa_message_id = ?", in.WAMessageID).Count(&n)
		if n > 0 {
			log.Printf("orchestrator: ignoring duplicate wamid=%s", in.WAMessageID)
			return nil
		}
	}

	// 5. Load prior history BEFORE saving this turn (so the inbound we just received isn't doubled).
	history := o.loadHistory(conv.ID)

	// 6. Save the inbound message.
	inboundBody := in.Text
	if inboundBody == "" {
		inboundBody = "(non-text message)"
	}
	if err := o.DB.Create(&models.Message{
		ConversationID: conv.ID,
		Direction:      models.DirectionIn,
		Body:           inboundBody,
		WAMessageID:    in.WAMessageID,
	}).Error; err != nil {
		return err
	}

	// 7. Bail out cleanly if there's no text content to answer.
	if in.Text == "" {
		return nil
	}

	// 8. Load school + decrypt AI key.
	var school models.School
	if err := o.DB.First(&school, subject.SchoolID).Error; err != nil {
		return err
	}
	aiKey, err := o.Cipher.DecryptString(school.AIAPIKeyCipher)
	if err != nil || aiKey == "" {
		return errors.New("orchestrator: school has no usable AI API key")
	}
	provider, err := ai.Build(school.AIProvider, school.AIModel, aiKey, o.DefaultClaudeModel, o.DefaultOpenAIModel)
	if err != nil {
		return err
	}

	// 9. Compose the effective system prompt.
	system := strings.TrimSpace(subject.SystemPrompt)
	if system == "" {
		system = defaultPromptFor(subject.Name)
	}
	system += "\n\nThe student you are helping is named " + student.Name + "."

	// 10. Call the model.
	answer, err := provider.Reply(ctx, system, history, in.Text)
	if err != nil {
		log.Printf("orchestrator: AI error: %v", err)
		answer = "Sorry — I couldn't get an answer right now. Please try again in a minute."
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		answer = "(no response)"
	}

	// 11. Decrypt subject's WhatsApp access token and send the reply.
	waToken, err := o.Cipher.DecryptString(subject.WAAccessTokenCipher)
	if err != nil || waToken == "" {
		return errors.New("orchestrator: subject has no WhatsApp access token")
	}
	wamid, err := o.WA.SendText(ctx, subject.WAPhoneNumberID, waToken, in.From, answer)
	if err != nil {
		log.Printf("orchestrator: WA send error: %v", err)
		// Still persist the outbound attempt for the inbox.
	}

	// 12. Persist outbound message and bump conversation timestamp.
	now := time.Now()
	o.DB.Create(&models.Message{
		ConversationID: conv.ID,
		Direction:      models.DirectionOut,
		Body:           answer,
		WAMessageID:    wamid,
	})
	o.DB.Model(&models.Conversation{}).Where("id = ?", conv.ID).Update("last_message_at", now)
	return nil
}

func (o *Orchestrator) findEnrolledStudent(subjectID, schoolID uint, fromPhone string) (*models.Student, error) {
	// WhatsApp sends numbers without the leading "+". Normalize both sides.
	want := "+" + strings.TrimPrefix(fromPhone, "+")
	alt := strings.TrimPrefix(fromPhone, "+")

	var student models.Student
	err := o.DB.
		Joins("JOIN subject_students ss ON ss.student_id = students.id AND ss.subject_id = ?", subjectID).
		Where("students.school_id = ? AND (students.phone_number = ? OR students.phone_number = ?)", schoolID, want, alt).
		First(&student).Error
	if err != nil {
		return nil, err
	}
	return &student, nil
}

func (o *Orchestrator) upsertConversation(subjectID, studentID uint) (*models.Conversation, error) {
	var conv models.Conversation
	err := o.DB.Where("subject_id = ? AND student_id = ?", subjectID, studentID).First(&conv).Error
	if err == nil {
		return &conv, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	conv = models.Conversation{SubjectID: subjectID, StudentID: studentID, LastMessageAt: time.Now()}
	if err := o.DB.Create(&conv).Error; err != nil {
		return nil, err
	}
	return &conv, nil
}

func (o *Orchestrator) loadHistory(conversationID uint) []ai.ChatTurn {
	var msgs []models.Message
	o.DB.Where("conversation_id = ?", conversationID).
		Order("id DESC").Limit(o.HistoryLimit).Find(&msgs)
	// Reverse to chronological order. Caller invokes this BEFORE saving the new inbound,
	// so all rows are genuine prior turns.
	out := make([]ai.ChatTurn, 0, len(msgs))
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		role := "assistant"
		if m.Direction == models.DirectionIn {
			role = "user"
		}
		out = append(out, ai.ChatTurn{Role: role, Content: m.Body})
	}
	return out
}

func defaultPromptFor(subjectName string) string {
	return "You are a patient, encouraging " + subjectName +
		" tutor helping a school student over WhatsApp. " +
		"Explain step by step. Keep replies under 1500 characters. " +
		"If a question is outside " + subjectName + ", gently redirect."
}
