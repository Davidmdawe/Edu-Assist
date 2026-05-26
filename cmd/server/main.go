package main

import (
	"log"
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"

	"github.com/marketmx/whatsapp-edu/internal/chat"
	"github.com/marketmx/whatsapp-edu/internal/config"
	"github.com/marketmx/whatsapp-edu/internal/crypto"
	appdb "github.com/marketmx/whatsapp-edu/internal/db"
	"github.com/marketmx/whatsapp-edu/internal/handlers"
	"github.com/marketmx/whatsapp-edu/internal/middleware"
	"github.com/marketmx/whatsapp-edu/internal/web"
	"github.com/marketmx/whatsapp-edu/internal/whatsapp"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	gormDB, err := appdb.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}
	if err := appdb.AutoMigrate(gormDB); err != nil {
		log.Fatalf("auto-migrate: %v", err)
	}

	cipher, err := crypto.New(cfg.EncryptionKey)
	if err != nil {
		log.Fatalf("cipher: %v", err)
	}

	renderer, err := web.NewRenderer("templates")
	if err != nil {
		log.Fatalf("renderer: %v", err)
	}

	waClient := whatsapp.NewClient()
	orch := chat.New(gormDB, waClient, cipher, cfg.DefaultClaudeModel, cfg.DefaultOpenAIModel)

	auth := &handlers.AuthHandler{DB: gormDB, R: renderer}
	dash := &handlers.DashboardHandler{DB: gormDB, R: renderer}
	inbox := &handlers.InboxHandler{DB: gormDB, R: renderer}
	subjects := &handlers.SubjectHandler{DB: gormDB, R: renderer, Cipher: cipher, BaseURL: cfg.BaseURL}
	students := &handlers.StudentHandler{DB: gormDB, R: renderer}
	teachers := &handlers.TeacherHandler{DB: gormDB, R: renderer}
	settings := &handlers.SettingsHandler{
		DB: gormDB, R: renderer, Cipher: cipher,
		DefaultClaudeModel: cfg.DefaultClaudeModel,
		DefaultOpenAIModel: cfg.DefaultOpenAIModel,
		BaseURL:            cfg.BaseURL,
		HasSharedSecret:    cfg.CallbackSharedSecret != "",
	}
	callback := &handlers.CallbackHandler{
		DB:           gormDB,
		Orchestrator: orch,
		SharedSecret: cfg.CallbackSharedSecret,
	}

	r := gin.Default()

	store := cookie.NewStore([]byte(cfg.SessionSecret))
	store.Options(sessions.Options{
		Path:     "/",
		MaxAge:   60 * 60 * 24 * 14, // 14 days
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	r.Use(sessions.Sessions("whatsapp_edu_session", store))
	r.Static("/static", "static")

	// Lightsail / load-balancer health check.
	r.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	// Public routes.
	r.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/login") })
	r.GET("/login", auth.ShowLogin)
	r.POST("/login", auth.DoLogin)
	r.GET("/register", auth.ShowRegister)
	r.POST("/register", auth.DoRegister)

	// Callback URL — public POST endpoint the upstream WhatsApp messaging service pushes to.
	// Optional X-Callback-Secret header is enforced when CALLBACK_SHARED_SECRET is set.
	r.POST("/callback/whatsapp", callback.Receive)

	// Authenticated routes.
	priv := r.Group("/")
	priv.Use(middleware.RequireAuth(gormDB))
	{
		priv.POST("/logout", auth.Logout)

		priv.GET("/dashboard", dash.Show)

		priv.GET("/inbox", inbox.List)
		priv.GET("/inbox/:id", inbox.Show)

		priv.GET("/subjects", subjects.List)
		priv.GET("/subjects/new", subjects.New)
		priv.POST("/subjects", subjects.Create)
		priv.GET("/subjects/:id/edit", subjects.Edit)
		priv.POST("/subjects/:id", subjects.Update)
		priv.POST("/subjects/:id/delete", subjects.Delete)

		priv.GET("/students", students.List)
		priv.GET("/students/new", students.New)
		priv.POST("/students", students.Create)
		priv.GET("/students/:id/edit", students.Edit)
		priv.POST("/students/:id", students.Update)
		priv.POST("/students/:id/delete", students.Delete)

		// Teacher + settings management is admin-only.
		admin := priv.Group("/")
		admin.Use(middleware.RequireAdmin())
		{
			admin.GET("/teachers", teachers.List)
			admin.GET("/teachers/new", teachers.New)
			admin.POST("/teachers", teachers.Create)
			admin.GET("/teachers/:id/edit", teachers.Edit)
			admin.POST("/teachers/:id", teachers.Update)
			admin.POST("/teachers/:id/delete", teachers.Delete)

			admin.GET("/settings", settings.Show)
			admin.POST("/settings", settings.Update)
		}
	}

	log.Printf("listening on %s", cfg.Addr)
	if err := r.Run(cfg.Addr); err != nil {
		log.Fatal(err)
	}
}
