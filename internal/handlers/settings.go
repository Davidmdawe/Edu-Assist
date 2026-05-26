package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/marketmx/whatsapp-edu/internal/crypto"
	"github.com/marketmx/whatsapp-edu/internal/models"
	"github.com/marketmx/whatsapp-edu/internal/web"
	"gorm.io/gorm"
)

type SettingsHandler struct {
	DB                 *gorm.DB
	R                  *web.Renderer
	Cipher             *crypto.Cipher
	DefaultClaudeModel string
	DefaultOpenAIModel string
	BaseURL            string
	HasSharedSecret    bool
}

func (h *SettingsHandler) Show(c *gin.Context) {
	user := currentUser(c)
	var school models.School
	h.DB.First(&school, user.SchoolID)
	h.R.Render(c, "settings/index.html", gin.H{
		"Title":              "School settings",
		"School":             school,
		"HasKey":             school.AIAPIKeyCipher != "",
		"DefaultClaudeModel": h.DefaultClaudeModel,
		"DefaultOpenAIModel": h.DefaultOpenAIModel,
		"CallbackURL":        h.BaseURL + "/callback/whatsapp",
		"HasSharedSecret":    h.HasSharedSecret,
	})
}

func (h *SettingsHandler) Update(c *gin.Context) {
	user := currentUser(c)
	var school models.School
	if err := h.DB.First(&school, user.SchoolID).Error; err != nil {
		c.String(http.StatusNotFound, "Not found")
		return
	}

	school.Name = strings.TrimSpace(c.PostForm("name"))
	provider := strings.TrimSpace(c.PostForm("ai_provider"))
	if provider != "claude" && provider != "openai" {
		provider = "claude"
	}
	school.AIProvider = provider
	school.AIModel = strings.TrimSpace(c.PostForm("ai_model"))
	if school.AIModel == "" {
		if provider == "claude" {
			school.AIModel = h.DefaultClaudeModel
		} else {
			school.AIModel = h.DefaultOpenAIModel
		}
	}

	if key := strings.TrimSpace(c.PostForm("ai_api_key")); key != "" {
		enc, err := h.Cipher.EncryptString(key)
		if err != nil {
			h.R.Render(c, "settings/index.html", gin.H{
				"Title": "School settings", "School": school, "Error": "Could not encrypt API key",
			})
			return
		}
		school.AIAPIKeyCipher = enc
	}

	if err := h.DB.Save(&school).Error; err != nil {
		h.R.Render(c, "settings/index.html", gin.H{"Title": "School settings", "School": school, "Error": err.Error()})
		return
	}
	c.Redirect(http.StatusFound, "/settings")
}
