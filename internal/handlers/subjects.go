package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/marketmx/whatsapp-edu/internal/crypto"
	"github.com/marketmx/whatsapp-edu/internal/models"
	"github.com/marketmx/whatsapp-edu/internal/web"
	"gorm.io/gorm"
)

type SubjectHandler struct {
	DB     *gorm.DB
	R      *web.Renderer
	Cipher *crypto.Cipher
	// BaseURL is used to display the webhook URL students/Meta should point at.
	BaseURL string
}

func (h *SubjectHandler) List(c *gin.Context) {
	user := currentUser(c)
	q := h.DB.Preload("Teachers").Preload("Students").Where("school_id = ?", user.SchoolID)
	if !user.IsAdmin() {
		// Teachers see only subjects assigned to them.
		q = q.Joins("JOIN subject_teachers st ON st.subject_id = subjects.id AND st.user_id = ?", user.ID)
	}
	var subjects []models.Subject
	q.Order("name ASC").Find(&subjects)
	h.R.Render(c, "subjects/index.html", gin.H{
		"Title":    "Subjects",
		"Subjects": subjects,
	})
}

func (h *SubjectHandler) New(c *gin.Context) {
	user := currentUser(c)
	if !user.IsAdmin() {
		c.String(http.StatusForbidden, "Admins only")
		return
	}
	h.R.Render(c, "subjects/form.html", gin.H{
		"Title":       "New subject",
		"Subject":     models.Subject{},
		"CallbackURL": h.BaseURL + "/callback/whatsapp",
	})
}

func (h *SubjectHandler) Create(c *gin.Context) {
	user := currentUser(c)
	if !user.IsAdmin() {
		c.String(http.StatusForbidden, "Admins only")
		return
	}

	subj := models.Subject{
		SchoolID:          user.SchoolID,
		Name:              strings.TrimSpace(c.PostForm("name")),
		Code:              strings.TrimSpace(c.PostForm("code")),
		WAPhoneNumberID:   strings.TrimSpace(c.PostForm("wa_phone_number_id")),
		WABusinessAcctID:  strings.TrimSpace(c.PostForm("wa_business_acct_id")),
		MessagingClientID: strings.TrimSpace(c.PostForm("messaging_client_id")),
		SystemPrompt:      c.PostForm("system_prompt"),
	}
	if subj.Name == "" {
		h.R.Render(c, "subjects/form.html", gin.H{"Title": "New subject", "Subject": subj, "Error": "Name is required"})
		return
	}
	if token := strings.TrimSpace(c.PostForm("wa_access_token")); token != "" {
		enc, err := h.Cipher.EncryptString(token)
		if err != nil {
			h.R.Render(c, "subjects/form.html", gin.H{"Title": "New subject", "Subject": subj, "Error": "Could not encrypt token"})
			return
		}
		subj.WAAccessTokenCipher = enc
	}
	if err := h.DB.Create(&subj).Error; err != nil {
		h.R.Render(c, "subjects/form.html", gin.H{"Title": "New subject", "Subject": subj, "Error": err.Error()})
		return
	}
	c.Redirect(http.StatusFound, "/subjects/"+strconv.Itoa(int(subj.ID))+"/edit")
}

func (h *SubjectHandler) Edit(c *gin.Context) {
	user := currentUser(c)
	subj, ok := h.loadOwned(c, user)
	if !ok {
		return
	}
	h.R.Render(c, "subjects/form.html", gin.H{
		"Title":       "Edit " + subj.Name,
		"Subject":     subj,
		"CallbackURL": h.BaseURL + "/callback/whatsapp",
		"HasToken":    subj.WAAccessTokenCipher != "",
	})
}

func (h *SubjectHandler) Update(c *gin.Context) {
	user := currentUser(c)
	if !user.IsAdmin() {
		c.String(http.StatusForbidden, "Admins only")
		return
	}
	subj, ok := h.loadOwned(c, user)
	if !ok {
		return
	}

	subj.Name = strings.TrimSpace(c.PostForm("name"))
	subj.Code = strings.TrimSpace(c.PostForm("code"))
	subj.WAPhoneNumberID = strings.TrimSpace(c.PostForm("wa_phone_number_id"))
	subj.WABusinessAcctID = strings.TrimSpace(c.PostForm("wa_business_acct_id"))
	subj.MessagingClientID = strings.TrimSpace(c.PostForm("messaging_client_id"))
	subj.SystemPrompt = c.PostForm("system_prompt")

	if token := strings.TrimSpace(c.PostForm("wa_access_token")); token != "" {
		enc, err := h.Cipher.EncryptString(token)
		if err != nil {
			h.R.Render(c, "subjects/form.html", gin.H{"Title": "Edit", "Subject": subj, "Error": "Could not encrypt token"})
			return
		}
		subj.WAAccessTokenCipher = enc
	}

	if err := h.DB.Save(&subj).Error; err != nil {
		h.R.Render(c, "subjects/form.html", gin.H{"Title": "Edit", "Subject": subj, "Error": err.Error()})
		return
	}
	c.Redirect(http.StatusFound, "/subjects/"+strconv.Itoa(int(subj.ID))+"/edit")
}

func (h *SubjectHandler) Delete(c *gin.Context) {
	user := currentUser(c)
	if !user.IsAdmin() {
		c.String(http.StatusForbidden, "Admins only")
		return
	}
	subj, ok := h.loadOwned(c, user)
	if !ok {
		return
	}
	h.DB.Delete(&subj)
	c.Redirect(http.StatusFound, "/subjects")
}

func (h *SubjectHandler) loadOwned(c *gin.Context, user *models.User) (models.Subject, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.String(http.StatusBadRequest, "bad id")
		return models.Subject{}, false
	}
	var subj models.Subject
	if err := h.DB.Preload("Teachers").Preload("Students").
		Where("id = ? AND school_id = ?", id, user.SchoolID).First(&subj).Error; err != nil {
		c.String(http.StatusNotFound, "Not found")
		return models.Subject{}, false
	}
	if !user.IsAdmin() {
		// Teachers may only view subjects they are assigned to.
		ok := false
		for _, t := range subj.Teachers {
			if t.ID == user.ID {
				ok = true
				break
			}
		}
		if !ok {
			c.String(http.StatusForbidden, "Not assigned to this subject")
			return models.Subject{}, false
		}
	}
	return subj, true
}

func currentUser(c *gin.Context) *models.User {
	if v, ok := c.Get("currentUser"); ok {
		if u, ok := v.(*models.User); ok {
			return u
		}
	}
	return nil
}
