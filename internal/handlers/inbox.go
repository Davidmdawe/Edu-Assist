package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/marketmx/whatsapp-edu/internal/models"
	"github.com/marketmx/whatsapp-edu/internal/web"
	"gorm.io/gorm"
)

type InboxHandler struct {
	DB *gorm.DB
	R  *web.Renderer
}

func (h *InboxHandler) List(c *gin.Context) {
	user := currentUser(c)
	subjects := visibleSubjects(h.DB, user)

	selectedSubjectID, _ := strconv.Atoi(c.Query("subject_id"))

	q := h.DB.Preload("Subject").Preload("Student").Order("last_message_at DESC")
	if user.IsAdmin() {
		q = q.Joins("JOIN subjects ON subjects.id = conversations.subject_id").
			Where("subjects.school_id = ?", user.SchoolID)
	} else {
		ids := []uint{}
		for _, s := range subjects {
			ids = append(ids, s.ID)
		}
		if len(ids) == 0 {
			q = q.Where("1 = 0")
		} else {
			q = q.Where("subject_id IN ?", ids)
		}
	}
	if selectedSubjectID > 0 {
		q = q.Where("conversations.subject_id = ?", selectedSubjectID)
	}
	var convs []models.Conversation
	q.Limit(200).Find(&convs)

	h.R.Render(c, "inbox/index.html", gin.H{
		"Title":           "Inbox",
		"Conversations":   convs,
		"Subjects":        subjects,
		"SelectedSubject": selectedSubjectID,
	})
}

func (h *InboxHandler) Show(c *gin.Context) {
	user := currentUser(c)
	id, _ := strconv.Atoi(c.Param("id"))

	conv, ok := h.loadConv(c, user, uint(id))
	if !ok {
		return
	}
	var msgs []models.Message
	h.DB.Where("conversation_id = ?", conv.ID).Order("id ASC").Find(&msgs)

	// HTMX partial swap for live refresh:
	if c.GetHeader("HX-Request") == "true" && c.Query("partial") == "messages" {
		h.R.Partial(c, "inbox/messages_partial.html", gin.H{
			"Messages":     msgs,
			"Conversation": conv,
		})
		return
	}

	h.R.Render(c, "inbox/conversation.html", gin.H{
		"Title":        conv.Student.Name + " — " + conv.Subject.Name,
		"Conversation": conv,
		"Messages":     msgs,
	})
}

func (h *InboxHandler) loadConv(c *gin.Context, user *models.User, id uint) (*models.Conversation, bool) {
	var conv models.Conversation
	q := h.DB.Preload("Subject").Preload("Student").Where("conversations.id = ?", id)
	if user.IsAdmin() {
		q = q.Joins("JOIN subjects ON subjects.id = conversations.subject_id").
			Where("subjects.school_id = ?", user.SchoolID)
	} else {
		q = q.Joins(`JOIN subject_teachers st ON st.subject_id = conversations.subject_id AND st.user_id = ?`, user.ID)
	}
	if err := q.First(&conv).Error; err != nil {
		c.String(http.StatusNotFound, "Not found")
		return nil, false
	}
	return &conv, true
}
