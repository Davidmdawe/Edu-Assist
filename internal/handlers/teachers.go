package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/marketmx/whatsapp-edu/internal/models"
	"github.com/marketmx/whatsapp-edu/internal/web"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type TeacherHandler struct {
	DB *gorm.DB
	R  *web.Renderer
}

func (h *TeacherHandler) List(c *gin.Context) {
	user := currentUser(c)
	var teachers []models.User
	h.DB.Preload("Subjects").
		Where("school_id = ? AND role IN ?", user.SchoolID, []string{models.RoleTeacher, models.RoleAdmin}).
		Order("name ASC").Find(&teachers)
	h.R.Render(c, "teachers/index.html", gin.H{
		"Title":    "Teachers",
		"Teachers": teachers,
	})
}

func (h *TeacherHandler) New(c *gin.Context) {
	user := currentUser(c)
	h.R.Render(c, "teachers/form.html", gin.H{
		"Title":    "New teacher",
		"Teacher":  models.User{Role: models.RoleTeacher},
		"Subjects": allSchoolSubjects(h.DB, user.SchoolID),
	})
}

func (h *TeacherHandler) Create(c *gin.Context) {
	user := currentUser(c)
	subjects := allSchoolSubjects(h.DB, user.SchoolID)

	t := models.User{
		SchoolID: user.SchoolID,
		Name:     strings.TrimSpace(c.PostForm("name")),
		Email:    strings.ToLower(strings.TrimSpace(c.PostForm("email"))),
		Role:     roleOrDefault(c.PostForm("role")),
	}
	password := c.PostForm("password")
	if t.Name == "" || t.Email == "" || len(password) < 8 {
		h.R.Render(c, "teachers/form.html", gin.H{"Title": "New teacher", "Teacher": t, "Subjects": subjects, "Error": "Name, email, and 8+ char password are required"})
		return
	}
	var exists int64
	h.DB.Model(&models.User{}).Where("email = ?", t.Email).Count(&exists)
	if exists > 0 {
		h.R.Render(c, "teachers/form.html", gin.H{"Title": "New teacher", "Teacher": t, "Subjects": subjects, "Error": "Email already in use"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		h.R.Render(c, "teachers/form.html", gin.H{"Title": "New teacher", "Teacher": t, "Subjects": subjects, "Error": "Hash failed"})
		return
	}
	t.PasswordHash = string(hash)

	subjIDs := c.PostFormArray("subject_ids")
	var pick []models.Subject
	allowed := map[uint]bool{}
	for _, s := range subjects {
		allowed[s.ID] = true
	}
	for _, sid := range subjIDs {
		id, _ := strconv.Atoi(sid)
		if allowed[uint(id)] {
			pick = append(pick, models.Subject{ID: uint(id)})
		}
	}

	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&t).Error; err != nil {
			return err
		}
		if len(pick) > 0 {
			return tx.Model(&t).Association("Subjects").Append(pick)
		}
		return nil
	})
	if err != nil {
		h.R.Render(c, "teachers/form.html", gin.H{"Title": "New teacher", "Teacher": t, "Subjects": subjects, "Error": err.Error()})
		return
	}
	c.Redirect(http.StatusFound, "/teachers")
}

func (h *TeacherHandler) Edit(c *gin.Context) {
	user := currentUser(c)
	id, _ := strconv.Atoi(c.Param("id"))
	var t models.User
	if err := h.DB.Preload("Subjects").
		Where("id = ? AND school_id = ?", id, user.SchoolID).First(&t).Error; err != nil {
		c.String(http.StatusNotFound, "Not found")
		return
	}
	h.R.Render(c, "teachers/form.html", gin.H{
		"Title":    "Edit " + t.Name,
		"Teacher":  t,
		"Subjects": allSchoolSubjects(h.DB, user.SchoolID),
	})
}

func (h *TeacherHandler) Update(c *gin.Context) {
	user := currentUser(c)
	id, _ := strconv.Atoi(c.Param("id"))
	var t models.User
	if err := h.DB.Where("id = ? AND school_id = ?", id, user.SchoolID).First(&t).Error; err != nil {
		c.String(http.StatusNotFound, "Not found")
		return
	}
	t.Name = strings.TrimSpace(c.PostForm("name"))
	t.Email = strings.ToLower(strings.TrimSpace(c.PostForm("email")))
	t.Role = roleOrDefault(c.PostForm("role"))
	if pw := c.PostForm("password"); pw != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
		if err == nil {
			t.PasswordHash = string(hash)
		}
	}

	subjects := allSchoolSubjects(h.DB, user.SchoolID)
	subjIDs := c.PostFormArray("subject_ids")
	var pick []models.Subject
	for _, sid := range subjIDs {
		idI, _ := strconv.Atoi(sid)
		pick = append(pick, models.Subject{ID: uint(idI)})
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&t).Error; err != nil {
			return err
		}
		return tx.Model(&t).Association("Subjects").Replace(pick)
	})
	if err != nil {
		h.R.Render(c, "teachers/form.html", gin.H{"Title": "Edit", "Teacher": t, "Subjects": subjects, "Error": err.Error()})
		return
	}
	c.Redirect(http.StatusFound, "/teachers")
}

func (h *TeacherHandler) Delete(c *gin.Context) {
	user := currentUser(c)
	id, _ := strconv.Atoi(c.Param("id"))
	if uint(id) == user.ID {
		c.String(http.StatusBadRequest, "Cannot delete yourself")
		return
	}
	h.DB.Where("id = ? AND school_id = ?", id, user.SchoolID).Delete(&models.User{})
	c.Redirect(http.StatusFound, "/teachers")
}

func roleOrDefault(r string) string {
	if r == models.RoleAdmin {
		return models.RoleAdmin
	}
	return models.RoleTeacher
}

func allSchoolSubjects(db *gorm.DB, schoolID uint) []models.Subject {
	var subjects []models.Subject
	db.Where("school_id = ?", schoolID).Order("name ASC").Find(&subjects)
	return subjects
}
