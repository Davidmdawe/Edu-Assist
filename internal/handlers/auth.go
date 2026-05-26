package handlers

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/marketmx/whatsapp-edu/internal/middleware"
	"github.com/marketmx/whatsapp-edu/internal/models"
	"github.com/marketmx/whatsapp-edu/internal/web"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthHandler struct {
	DB *gorm.DB
	R  *web.Renderer
}

func (h *AuthHandler) ShowLogin(c *gin.Context) {
	h.R.Render(c, "auth/login.html", gin.H{"Title": "Sign in"})
}

func (h *AuthHandler) DoLogin(c *gin.Context) {
	email := strings.ToLower(strings.TrimSpace(c.PostForm("email")))
	password := c.PostForm("password")

	var user models.User
	if err := h.DB.Where("email = ?", email).First(&user).Error; err != nil {
		h.R.Render(c, "auth/login.html", gin.H{"Title": "Sign in", "Error": "Invalid email or password", "Email": email})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		h.R.Render(c, "auth/login.html", gin.H{"Title": "Sign in", "Error": "Invalid email or password", "Email": email})
		return
	}

	sess := sessions.Default(c)
	sess.Set(middleware.SessionUserIDKey, user.ID)
	if err := sess.Save(); err != nil {
		h.R.Render(c, "auth/login.html", gin.H{"Title": "Sign in", "Error": "Could not start session"})
		return
	}
	c.Redirect(http.StatusFound, "/dashboard")
}

func (h *AuthHandler) ShowRegister(c *gin.Context) {
	h.R.Render(c, "auth/register.html", gin.H{"Title": "Create your school"})
}

var slugRE = regexp.MustCompile(`[^a-z0-9]+`)

func (h *AuthHandler) DoRegister(c *gin.Context) {
	schoolName := strings.TrimSpace(c.PostForm("school_name"))
	adminName := strings.TrimSpace(c.PostForm("name"))
	email := strings.ToLower(strings.TrimSpace(c.PostForm("email")))
	password := c.PostForm("password")

	bad := func(msg string) {
		h.R.Render(c, "auth/register.html", gin.H{
			"Title":      "Create your school",
			"Error":      msg,
			"SchoolName": schoolName,
			"Name":       adminName,
			"Email":      email,
		})
	}

	if schoolName == "" || adminName == "" || email == "" || len(password) < 8 {
		bad("All fields are required (password must be 8+ chars)")
		return
	}

	var exists int64
	h.DB.Model(&models.User{}).Where("email = ?", email).Count(&exists)
	if exists > 0 {
		bad("That email is already registered")
		return
	}

	slug := strings.Trim(slugRE.ReplaceAllString(strings.ToLower(schoolName), "-"), "-")
	if slug == "" {
		slug = "school"
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		bad("Could not hash password")
		return
	}

	// Create school + admin user atomically.
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		school := models.School{Name: schoolName, Slug: uniqueSlug(tx, slug), AIProvider: "claude"}
		if err := tx.Create(&school).Error; err != nil {
			return err
		}
		user := models.User{
			SchoolID:     school.ID,
			Email:        email,
			PasswordHash: string(hash),
			Name:         adminName,
			Role:         models.RoleAdmin,
		}
		return tx.Create(&user).Error
	})
	if err != nil {
		bad("Could not create account: " + err.Error())
		return
	}

	// Auto-login.
	var user models.User
	_ = h.DB.Where("email = ?", email).First(&user).Error
	sess := sessions.Default(c)
	sess.Set(middleware.SessionUserIDKey, user.ID)
	_ = sess.Save()
	c.Redirect(http.StatusFound, "/dashboard")
}

func (h *AuthHandler) Logout(c *gin.Context) {
	sess := sessions.Default(c)
	sess.Clear()
	_ = sess.Save()
	c.Redirect(http.StatusFound, "/login")
}

func uniqueSlug(tx *gorm.DB, base string) string {
	slug := base
	for i := 2; i < 1000; i++ {
		var n int64
		tx.Model(&models.School{}).Where("slug = ?", slug).Count(&n)
		if n == 0 {
			return slug
		}
		slug = base + "-" + itoa(i)
	}
	return base
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	digits := "0123456789"
	out := ""
	for i > 0 {
		out = string(digits[i%10]) + out
		i /= 10
	}
	return out
}
