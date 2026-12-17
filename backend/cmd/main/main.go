// @title           Design Portfolio API
// @version         1.0
// @description     Backend API for Olga's design portfolio.
// @host            localhost:8080
// @BasePath        /api/v1
// @securityDefinitions.apikey  BearerAuth
// @in              header
// @name            Authorization
package main

import (
	"context"
	"flag"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"design-profile/backend/config"
	"design-profile/backend/config/about"
	_ "design-profile/backend/docs"
	"design-profile/backend/internal/email"
	"design-profile/backend/internal/handler"
	"design-profile/backend/internal/middleware"
	"design-profile/backend/internal/model"
	"design-profile/backend/internal/repository"
	"design-profile/backend/internal/service"
	"design-profile/backend/internal/tasks"
	"design-profile/backend/migrations"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func main() {
	cfgPath := flag.String("config", "./config/config.yaml", "path to config file")
	flag.Parse()

	// Структурированный логгер: время | уровень | сообщение | поля.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx := context.Background()

	// Connect to PostgreSQL.
	pool, err := repository.NewPool(ctx, cfg.Database.DSN())
	if err != nil {
		log.Fatalf("connect to database: %v", err)
	}
	defer pool.Close()

	// Run migrations.
	if err := repository.Migrate(ctx, pool, migrations.FS); err != nil {
		log.Fatalf("run migrations: %v", err)
	}

	// Load designer contacts from YAML file.
	aboutDir := filepath.Join(filepath.Dir(*cfgPath), "about")
	aboutContacts, err := about.LoadContacts(filepath.Join(aboutDir, "contacts.yaml"))
	if err != nil {
		log.Fatalf("load about contacts: %v", err)
	}

	bio, err := about.LoadBio(filepath.Join(aboutDir, "bio.txt"))
	if err != nil {
		slog.Warn("about bio not loaded", "err", err)
	}
	bioEn, err := about.LoadBio(filepath.Join(aboutDir, "bio.en.txt"))
	if err != nil {
		slog.Warn("english about bio not loaded", "err", err)
	}

	faq, err := about.LoadFAQ(filepath.Join(aboutDir, "faq.yaml"))
	if err != nil {
		log.Fatalf("load faq: %v", err)
	}

	photoPath := ""
	photoURL := ""
	if aboutContacts.Photo != "" {
		photoPath = filepath.Join(aboutDir, aboutContacts.Photo)
		photoURL = "/about/photo"
	}

	// Build dependency tree.
	otpRepo := repository.NewOTPRepository(pool)
	projectRepo := repository.NewProjectRepository(pool)
	requestRepo := repository.NewRequestRepository(pool)

	emailClient := email.NewClient(
		cfg.Email.SMTPHost, cfg.Email.SMTPPort,
		cfg.Email.Username, cfg.Email.Password, cfg.Email.Sender,
	)

	authSvc := service.NewAuthService(otpRepo, emailClient, cfg.Email.AdminEmail, cfg.JWT.Secret, cfg.JWT.ExpirationHours)
	projectSvc := service.NewProjectService(projectRepo)
	requestSvc := service.NewRequestService(requestRepo, repository.NewBlacklistRepository(pool))
	contactSvc := service.NewContactService(&model.Contacts{
		Email:     aboutContacts.Email,
		Instagram: aboutContacts.Instagram,
		Telegram:  aboutContacts.Telegram,
		Bio:       bio,
		BioEn:     bioEn,
		PhotoURL:  photoURL,
	}, photoPath)

	// Web copies of photos uploaded before they existed; the server starts meanwhile.
	go projectSvc.MakeMissingCopies(context.Background())

	// Background tasks (outbox): for now, emails to the admins about new requests,
	// sent to the addresses in notifications.yaml next to the main config.
	notifications, err := config.LoadNotifications(filepath.Join(filepath.Dir(*cfgPath), "notifications.yaml"))
	if err != nil {
		log.Fatalf("load notifications: %v", err)
	}
	var recipients []string
	siteURL := ""
	pace := tasks.DefaultSettings
	if notifications != nil {
		recipients = notifications.NewOrder.Recipients
		siteURL = notifications.SiteURL
		pace = notifications.Outbox.Settings()
	}
	taskWorker := tasks.NewWorker(repository.NewTaskRepository(pool), pace)
	// Registered even without recipients: notifications queued earlier then fail
	// as fatal with a clear reason instead of waiting forever.
	taskWorker.Handle(model.TaskNewOrderNotification, tasks.NewOrderNotification(emailClient, recipients, siteURL))
	if len(recipients) > 0 {
		requestSvc.NotifyAdmins(taskWorker.Wake)
		slog.Info("new request notifications are on", "recipients", len(recipients),
			"delay", pace.Delay, "error_delay", pace.ErrorDelay, "no_tasks_delay", pace.NoTasksDelay)
	} else {
		slog.Warn("new request notifications are off: no new_order.recipients in notifications.yaml")
	}
	go taskWorker.Run(context.Background())

	authH := handler.NewAuthHandler(authSvc)
	projectH := handler.NewProjectHandler(projectSvc)
	requestH := handler.NewRequestHandler(requestSvc)
	contactH := handler.NewContactHandler(contactSvc)
	faqH := handler.NewFAQHandler(faq)
	healthH := handler.NewHealthHandler(pool)

	r := gin.Default()

	// Global CORS middleware.
	r.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})

	// Swagger UI.
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// Health check: /health for the deploy script on the server itself,
	// /api/v1/health for checks through nginx, which only proxies /api/.
	r.GET("/health", healthH.Health)

	// API v1 routes.
	v1 := r.Group("/api/v1")
	v1.GET("/health", healthH.Health)

	// Public auth routes.
	authGroup := v1.Group("/auth")
	{
		authGroup.POST("/request-otp", authH.RequestOTP)
		authGroup.POST("/verify-otp", authH.VerifyOTP)
	}

	// Public project routes.
	projectsGroup := v1.Group("/projects")
	{
		projectsGroup.GET("", projectH.ListProjects)
		projectsGroup.GET("/:id", projectH.GetProject)
		projectsGroup.GET("/:id/media/:mediaId", projectH.ServeMedia)
	}

	// Public contact routes.
	v1.GET("/contacts", contactH.GetContacts)
	v1.GET("/about/photo", contactH.ServePhoto)
	v1.GET("/faq", faqH.ListFAQ)

	// Public request submission.
	v1.POST("/requests", requestH.CreateRequest)

	// Admin routes (require JWT).
	admin := v1.Group("/admin")
	admin.Use(middleware.RequireAuth(cfg.JWT.Secret))
	{
		// Project management.
		adminProjects := admin.Group("/projects")
		{
			adminProjects.POST("", projectH.CreateProject)
			adminProjects.PUT("/order", projectH.ReorderProjects)
			adminProjects.PUT("/:id", projectH.UpdateProject)
			adminProjects.DELETE("/:id", projectH.DeleteProject)
			adminProjects.POST("/:id/media", projectH.AddMedia)
			adminProjects.PUT("/:id/media/order", projectH.ReorderMedia)
			adminProjects.DELETE("/:id/media/:mediaId", projectH.DeleteMedia)
		}

		// Requests management.
		adminRequests := admin.Group("/requests")
		{
			adminRequests.GET("", requestH.ListRequests)
			adminRequests.GET("/:id", requestH.GetRequest)
			adminRequests.POST("/:id/blacklist", requestH.BlacklistRequest)
			adminRequests.DELETE("/:id/blacklist", requestH.UnblacklistRequest)
			adminRequests.GET("/:id/attachments/:attachmentId", requestH.ServeAttachment)
		}

	}

	addr := cfg.Server.Addr()
	log.Printf("starting server on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
