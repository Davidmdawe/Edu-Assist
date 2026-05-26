package middleware

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/marketmx/whatsapp-edu/internal/models"
	"gorm.io/gorm"
)

const SessionUserIDKey = "uid"

// RequireAuth loads the current user from session and aborts to /login if missing.
// Also exposes the user + school on the gin context for handlers/templates.
func RequireAuth(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		sess := sessions.Default(c)
		raw := sess.Get(SessionUserIDKey)
		if raw == nil {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		uid, ok := raw.(uint)
		if !ok {
			// gob may decode as int / int64 depending on platform
			switch v := raw.(type) {
			case int:
				uid = uint(v)
			case int64:
				uid = uint(v)
			default:
				sess.Clear()
				_ = sess.Save()
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
		}

		var user models.User
		if err := db.Preload("School").First(&user, uid).Error; err != nil {
			sess.Clear()
			_ = sess.Save()
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}

		c.Set("currentUser", &user)
		c.Set("currentSchool", &user.School)
		c.Next()
	}
}

// RequireAdmin aborts with 403 if the current user is not the school admin.
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		uRaw, _ := c.Get("currentUser")
		u, ok := uRaw.(*models.User)
		if !ok || !u.IsAdmin() {
			c.String(http.StatusForbidden, "Admins only")
			c.Abort()
			return
		}
		c.Next()
	}
}
