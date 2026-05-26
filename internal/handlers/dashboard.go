package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/marketmx/whatsapp-edu/internal/models"
	"github.com/marketmx/whatsapp-edu/internal/web"
	"gorm.io/gorm"
)

type DashboardHandler struct {
	DB *gorm.DB
	R  *web.Renderer
}

type dashboardStats struct {
	Subjects      int64
	Teachers      int64
	Students      int64
	Conversations int64
	MessagesToday int64
}

func (h *DashboardHandler) Show(c *gin.Context) {
	user := currentUser(c)
	var s dashboardStats

	// Scope counts to the school. For teachers, scope further to their subjects.
	subjectIDs := []uint{}
	{
		var subjects []models.Subject
		q := h.DB.Where("school_id = ?", user.SchoolID)
		if !user.IsAdmin() {
			q = q.Joins("JOIN subject_teachers st ON st.subject_id = subjects.id AND st.user_id = ?", user.ID)
		}
		q.Find(&subjects)
		for _, s := range subjects {
			subjectIDs = append(subjectIDs, s.ID)
		}
		s.Subjects = int64(len(subjects))
	}

	h.DB.Model(&models.User{}).Where("school_id = ?", user.SchoolID).Count(&s.Teachers)

	if user.IsAdmin() {
		h.DB.Model(&models.Student{}).Where("school_id = ?", user.SchoolID).Count(&s.Students)
		h.DB.Model(&models.Conversation{}).
			Joins("JOIN subjects ON subjects.id = conversations.subject_id").
			Where("subjects.school_id = ?", user.SchoolID).Count(&s.Conversations)
		h.DB.Raw(`SELECT COUNT(*) FROM messages m
		          JOIN conversations c ON c.id = m.conversation_id
		          JOIN subjects sub ON sub.id = c.subject_id
		          WHERE sub.school_id = ? AND m.created_at::date = CURRENT_DATE`, user.SchoolID).Scan(&s.MessagesToday)
	} else if len(subjectIDs) > 0 {
		h.DB.Model(&models.Student{}).
			Joins("JOIN subject_students ss ON ss.student_id = students.id").
			Where("students.school_id = ? AND ss.subject_id IN ?", user.SchoolID, subjectIDs).
			Distinct("students.id").Count(&s.Students)
		h.DB.Model(&models.Conversation{}).Where("subject_id IN ?", subjectIDs).Count(&s.Conversations)
		h.DB.Raw(`SELECT COUNT(*) FROM messages m
		          JOIN conversations c ON c.id = m.conversation_id
		          WHERE c.subject_id IN ? AND m.created_at::date = CURRENT_DATE`, subjectIDs).Scan(&s.MessagesToday)
	}

	// Recent conversations preview (up to 5).
	var recent []models.Conversation
	rq := h.DB.Preload("Subject").Preload("Student").Order("last_message_at DESC").Limit(5)
	if user.IsAdmin() {
		rq = rq.Joins("JOIN subjects ON subjects.id = conversations.subject_id").
			Where("subjects.school_id = ?", user.SchoolID)
	} else if len(subjectIDs) > 0 {
		rq = rq.Where("subject_id IN ?", subjectIDs)
	} else {
		rq = rq.Where("1 = 0")
	}
	rq.Find(&recent)

	h.R.Render(c, "dashboard/index.html", gin.H{
		"Title":  "Dashboard",
		"Stats":  s,
		"Recent": recent,
	})
}
