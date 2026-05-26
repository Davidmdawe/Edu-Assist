package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/marketmx/whatsapp-edu/internal/models"
	"github.com/marketmx/whatsapp-edu/internal/web"
	"gorm.io/gorm"
)

type StudentHandler struct {
	DB *gorm.DB
	R  *web.Renderer
}

func (h *StudentHandler) List(c *gin.Context) {
	user := currentUser(c)
	q := h.DB.Preload("Subjects").Where("school_id = ?", user.SchoolID)

	// Filter by subject for teachers (and admins who want to drill down)
	subjectIDStr := c.Query("subject_id")
	if subjectIDStr != "" {
		if sid, err := strconv.Atoi(subjectIDStr); err == nil {
			q = q.Joins("JOIN subject_students ss ON ss.student_id = students.id AND ss.subject_id = ?", sid)
		}
	} else if !user.IsAdmin() {
		// Teachers without explicit subject filter: scope to subjects they teach.
		q = q.Joins(`JOIN subject_students ss ON ss.student_id = students.id
		             JOIN subject_teachers st ON st.subject_id = ss.subject_id AND st.user_id = ?`, user.ID).
			Distinct("students.*")
	}

	var students []models.Student
	q.Order("name ASC").Find(&students)

	subjects := visibleSubjects(h.DB, user)

	h.R.Render(c, "students/index.html", gin.H{
		"Title":            "Students",
		"Students":         students,
		"Subjects":         subjects,
		"SelectedSubject":  subjectIDStr,
	})
}

func (h *StudentHandler) New(c *gin.Context) {
	user := currentUser(c)
	subjects := visibleSubjects(h.DB, user)
	h.R.Render(c, "students/form.html", gin.H{
		"Title":    "New student",
		"Student":  models.Student{},
		"Subjects": subjects,
	})
}

func (h *StudentHandler) Create(c *gin.Context) {
	user := currentUser(c)
	student := models.Student{
		SchoolID:    user.SchoolID,
		Name:        strings.TrimSpace(c.PostForm("name")),
		PhoneNumber: normalizePhone(c.PostForm("phone_number")),
		Grade:       strings.TrimSpace(c.PostForm("grade")),
	}
	subjects := visibleSubjects(h.DB, user)

	if student.Name == "" || student.PhoneNumber == "" {
		h.R.Render(c, "students/form.html", gin.H{
			"Title": "New student", "Student": student, "Subjects": subjects,
			"Error": "Name and WhatsApp number are required",
		})
		return
	}

	subjIDs := c.PostFormArray("subject_ids")
	allowed := allowedSubjectIDs(subjects)
	var pick []models.Subject
	for _, sid := range subjIDs {
		id, _ := strconv.Atoi(sid)
		if allowed[uint(id)] {
			pick = append(pick, models.Subject{ID: uint(id)})
		}
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&student).Error; err != nil {
			return err
		}
		if len(pick) > 0 {
			return tx.Model(&student).Association("Subjects").Append(pick)
		}
		return nil
	})
	if err != nil {
		h.R.Render(c, "students/form.html", gin.H{
			"Title": "New student", "Student": student, "Subjects": subjects, "Error": err.Error(),
		})
		return
	}
	c.Redirect(http.StatusFound, "/students")
}

func (h *StudentHandler) Edit(c *gin.Context) {
	user := currentUser(c)
	id, _ := strconv.Atoi(c.Param("id"))
	var student models.Student
	if err := h.DB.Preload("Subjects").Where("id = ? AND school_id = ?", id, user.SchoolID).First(&student).Error; err != nil {
		c.String(http.StatusNotFound, "Not found")
		return
	}
	h.R.Render(c, "students/form.html", gin.H{
		"Title":    "Edit " + student.Name,
		"Student":  student,
		"Subjects": visibleSubjects(h.DB, user),
	})
}

func (h *StudentHandler) Update(c *gin.Context) {
	user := currentUser(c)
	id, _ := strconv.Atoi(c.Param("id"))
	var student models.Student
	if err := h.DB.Where("id = ? AND school_id = ?", id, user.SchoolID).First(&student).Error; err != nil {
		c.String(http.StatusNotFound, "Not found")
		return
	}
	student.Name = strings.TrimSpace(c.PostForm("name"))
	student.PhoneNumber = normalizePhone(c.PostForm("phone_number"))
	student.Grade = strings.TrimSpace(c.PostForm("grade"))

	subjects := visibleSubjects(h.DB, user)
	subjIDs := c.PostFormArray("subject_ids")
	allowed := allowedSubjectIDs(subjects)
	var pick []models.Subject
	for _, sid := range subjIDs {
		sidI, _ := strconv.Atoi(sid)
		if allowed[uint(sidI)] {
			pick = append(pick, models.Subject{ID: uint(sidI)})
		}
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&student).Error; err != nil {
			return err
		}
		// Replace associations (only for visible subjects — preserves teacher scoping).
		if user.IsAdmin() {
			return tx.Model(&student).Association("Subjects").Replace(pick)
		}
		// For teachers, only adjust the subjects they can see.
		visibleIDs := []uint{}
		for id := range allowed {
			visibleIDs = append(visibleIDs, id)
		}
		// Remove existing memberships in visible subjects, then re-add chosen.
		if err := tx.Where("student_id = ? AND subject_id IN ?", student.ID, visibleIDs).
			Delete(&models.SubjectStudent{}).Error; err != nil {
			return err
		}
		for _, s := range pick {
			if err := tx.Create(&models.SubjectStudent{StudentID: student.ID, SubjectID: s.ID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		h.R.Render(c, "students/form.html", gin.H{"Title": "Edit", "Student": student, "Subjects": subjects, "Error": err.Error()})
		return
	}
	c.Redirect(http.StatusFound, "/students")
}

func (h *StudentHandler) Delete(c *gin.Context) {
	user := currentUser(c)
	if !user.IsAdmin() {
		c.String(http.StatusForbidden, "Admins only")
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	h.DB.Where("id = ? AND school_id = ?", id, user.SchoolID).Delete(&models.Student{})
	c.Redirect(http.StatusFound, "/students")
}

func normalizePhone(s string) string {
	s = strings.TrimSpace(s)
	// Keep "+" and digits only.
	var b strings.Builder
	for i, r := range s {
		if i == 0 && r == '+' {
			b.WriteRune(r)
			continue
		}
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func visibleSubjects(db *gorm.DB, user *models.User) []models.Subject {
	var subjects []models.Subject
	q := db.Where("school_id = ?", user.SchoolID)
	if !user.IsAdmin() {
		q = q.Joins("JOIN subject_teachers st ON st.subject_id = subjects.id AND st.user_id = ?", user.ID)
	}
	q.Order("name ASC").Find(&subjects)
	return subjects
}

func allowedSubjectIDs(subjects []models.Subject) map[uint]bool {
	out := map[uint]bool{}
	for _, s := range subjects {
		out[s.ID] = true
	}
	return out
}
