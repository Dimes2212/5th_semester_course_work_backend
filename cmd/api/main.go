package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Dimes2212/5th_semester_course_work_backend/internal/admin"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/auth"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/chat"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/health"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/legal"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/listing"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/lookup"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/ratelimit"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/realtime"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/s3"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/user"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	appEnvironment := os.Getenv("APP_ENV")
	if appEnvironment == "" {
		appEnvironment = "local"
	}

	production := appEnvironment == "production"
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" && os.Getenv("PGHOST") == "" && !production {
		databaseURL = "postgres://campuslost:campuslost@localhost:5436/campuslost?sslmode=disable"
	}

	dbConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		log.Fatal("invalid PostgreSQL connection configuration")
	}
	if production && !validProductionSecret(dbConfig.ConnConfig.Password, 20) {
		log.Fatal("production requires a unique PostgreSQL password of at least 20 bytes")
	}
	db, err := pgxpool.NewWithConfig(ctx, dbConfig)
	if err != nil {
		log.Fatal("could not create PostgreSQL pool")
	}
	defer db.Close()

	pingCtx, cancelPing := context.WithTimeout(ctx, 10*time.Second)
	err = db.Ping(pingCtx)
	cancelPing()
	if err != nil {
		log.Fatal("could not connect to PostgreSQL; check host, database and credentials")
	}

	log.Println("connected to PostgreSQL")

	if len(os.Args) > 1 {
		if os.Args[1] != "admin-set" {
			log.Fatal("unknown command")
		}
		if err := provisionAdmin(ctx, db, os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if production && !validProductionSecret(jwtSecret, 32) {
		log.Fatal("production requires a unique JWT_SECRET of at least 32 bytes")
	}
	if jwtSecret == "" {
		jwtSecret = "local-development-secret-change-me-1234567890"
	}

	// настройка s3
	s3UseSSL, err := strconv.ParseBool(
		os.Getenv("S3_USE_SSL"),
	)
	if err != nil {
		log.Fatal("S3_USE_SSL must be true or false")
	}
	if production && (!s3UseSSL || os.Getenv("S3_ACCESS_KEY_ID") == "" || os.Getenv("S3_SECRET_ACCESS_KEY") == "") {
		log.Fatal("production requires S3 credentials and S3_USE_SSL=true")
	}

	objectStorage, err := s3.NewClient(s3.Config{
		Endpoint:        os.Getenv("S3_ENDPOINT"),
		Region:          os.Getenv("S3_REGION"),
		Bucket:          os.Getenv("S3_BUCKET"),
		AccessKeyID:     os.Getenv("S3_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("S3_SECRET_ACCESS_KEY"),
		UseSSL:          s3UseSSL,
	})
	if err != nil {
		log.Fatal("could not create S3 client; check endpoint configuration")
	}

	storageCheckCtx, cancelStorageCheck := context.WithTimeout(ctx, 10*time.Second)

	err = objectStorage.CheckBucket(storageCheckCtx)
	cancelStorageCheck()

	if err != nil {
		log.Fatal("could not connect to S3 bucket; check endpoint, credentials and permissions")
	}

	log.Println("connected to S3 bucket")

	jwtIssuer := os.Getenv("JWT_ISSUER")
	if jwtIssuer == "" {
		jwtIssuer = "campuslost"
	}

	accessTokenTTL := durationFromEnvironment("ACCESS_TOKEN_TTL", 15*time.Minute)
	refreshTokenTTL := durationFromEnvironment("REFRESH_TOKEN_TTL", 30*24*time.Hour)

	documents := legal.Documents{
		PrivacyURL:     strings.TrimSpace(os.Getenv("LEGAL_PRIVACY_URL")),
		ConsentURL:     strings.TrimSpace(os.Getenv("LEGAL_CONSENT_URL")),
		ConsentVersion: strings.TrimSpace(os.Getenv("LEGAL_CONSENT_VERSION")),
		SupportEmail:   strings.TrimSpace(os.Getenv("LEGAL_SUPPORT_EMAIL")),
	}
	var consentVersion string
	if documents.Available() {
		consentVersion = documents.ConsentVersion
	}

	// репа авторизации
	authRepository := auth.NewRepository(db)

	//cleanup рефрешей
	go auth.RunRefreshSessionCleanup(
		ctx,
		authRepository,
		log.Default(),
	)

	//сервис авторизации
	authService := auth.NewService(
		authRepository,
		jwtSecret,
		jwtIssuer,
		accessTokenTTL,
		refreshTokenTTL,
		consentVersion,
	)

	// ручка и мв авторизации
	authHandler := auth.NewHandler(authService)
	authMiddleware := auth.NewMiddleware(authService)

	// профиль пользователя
	userRepository := user.NewRepository(db)
	userService := user.NewService(userRepository)
	userHandler := user.NewHandler(userService)

	//лукапы для категорий
	lookupRepository := lookup.NewRepository(db)
	lookupService := lookup.NewService(lookupRepository)
	lookupHandler := lookup.NewHandler(lookupService)

	//листинги
	listingRepository := listing.NewRepository(db)
	listingService := listing.NewService(listingRepository, objectStorage)
	listingHandler := listing.NewHandler(listingService)

	//админка
	adminRepository := admin.NewRepository(db)
	adminService := admin.NewService(adminRepository, listingRepository, objectStorage)
	adminHandler := admin.NewHandler(adminService)

	// проверка состояния API
	healthHandler := health.NewHandler(db)

	//websocket
	realtimeHub := realtime.NewHub()
	realtimeHandler := realtime.NewHandler(realtimeHub)

	//чаты
	chatRepository := chat.NewRepository(db)
	chatService := chat.NewService(chatRepository, realtimeHub)
	chatHandler := chat.NewHandler(chatService)

	//роутер
	router := chi.NewRouter()

	// встроенные миддлвары
	router.Use(middleware.RequestID)
	router.Use(middleware.ClientIPFromRemoteAddr)
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)

	//маршруты
	router.Get("/health", healthHandler.Check)
	router.Get("/api/v1/legal", documents.ServeHTTP)

	router.Route("/api/v1/auth", func(router chi.Router) {
		router.With(ratelimit.ByClientIP(5, 10*time.Minute)).
			Post("/register", authHandler.Register)
		router.With(ratelimit.ByClientIP(10, time.Minute)).
			Post("/login", authHandler.Login)
		router.With(ratelimit.ByClientIP(30, time.Minute)).
			Post("/refresh", authHandler.Refresh)

		router.With(authMiddleware.Authenticate).
			Post("/logout", authHandler.Logout)
	})

	router.Get("/api/v1/categories", lookupHandler.GetCategories)
	router.Get("/api/v1/locations", lookupHandler.GetLocations)

	router.Get("/api/v1/listings", listingHandler.GetListingsFeed)

	router.Get("/api/v1/listings/{listingID}", listingHandler.GetListingByID)

	router.Group(func(router chi.Router) {
		router.Use(authMiddleware.Authenticate)

		router.Get("/api/v1/me", userHandler.GetMe)
		router.Patch("/api/v1/me", userHandler.UpdateName)
		router.Delete("/api/v1/me", userHandler.DeleteMe)
		router.Post("/api/v1/listings", listingHandler.CreateListing)
		router.Put("/api/v1/listings/{listingID}", listingHandler.UpdateListing)
		router.Post("/api/v1/listings/{listingID}/resolve", listingHandler.ResolveListing)
		router.Post("/api/v1/listings/{listingID}/report", listingHandler.ReportListing)
		router.Delete("/api/v1/listings/{listingID}", listingHandler.DeleteListing)
		router.Get("/api/v1/me/listings", listingHandler.GetMyListings)
		router.Post("/api/v1/listings/{listingID}/photos", listingHandler.AddListingPhoto)
		router.Delete("/api/v1/listings/{listingID}/photos/{photoID}", listingHandler.DeleteListingPhoto)
		router.Post("/api/v1/listings/{listingID}/conversations", chatHandler.CreateOrGetConversation)
		router.Get("/api/v1/me/conversations", chatHandler.GetMyConversations)
		router.Get("/api/v1/conversations/{conversationID}/messages", chatHandler.GetConversationMessages)
		router.Get("/api/v1/conversations/{conversationID}/safety", chatHandler.Safety)
		router.Put("/api/v1/conversations/{conversationID}/block", chatHandler.Safety)
		router.Delete("/api/v1/conversations/{conversationID}/block", chatHandler.Safety)
		router.With(ratelimit.ByUser(10, time.Minute)).
			Post("/api/v1/conversations/{conversationID}/reports", chatHandler.ReportConversation)
		router.With(ratelimit.ByClientIP(60, time.Minute)).Post(
			"/api/v1/conversations/{conversationID}/messages",
			chatHandler.CreateMessage,
		)
		router.Get("/api/v1/ws", realtimeHandler.Connect)
	})

	router.Route("/api/v1/admin", func(router chi.Router) {
		router.Use(authMiddleware.Authenticate)
		router.Use(authMiddleware.RequireAdmin)

		router.Get("/reports", adminHandler.GetReports)
		router.Patch("/reports/{id}", adminHandler.ResolveReport)
		router.Get("/users", adminHandler.GetAllUsers)
		router.Patch(
			"/users/{userID}/status",
			adminHandler.SetUserBlocked,
		)

		router.Get("/listings", adminHandler.GetAllListings)
		router.Delete(
			"/listings/{listingID}",
			adminHandler.SoftDeleteListingByID,
		)
		router.Patch(
			"/listings/{listingID}/restore",
			adminHandler.RestoreListingByID,
		)
	})

	// запуск сервера
	httpAddress := os.Getenv("HTTP_ADDRESS")
	if httpAddress == "" {
		httpAddress = ":8080"
	}

	server := &http.Server{
		Addr:              httpAddress,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      75 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)
	tlsCertFile := os.Getenv("TLS_CERT_FILE")
	tlsKeyFile := os.Getenv("TLS_KEY_FILE")

	if (tlsCertFile == "") != (tlsKeyFile == "") {
		log.Fatal("TLS_CERT_FILE and TLS_KEY_FILE must be set together")
	}

	// graceful shutdown
	go func() {
		var err error

		if tlsCertFile != "" {
			log.Printf("HTTPS server is listening on %s", httpAddress)
			err = server.ListenAndServeTLS(tlsCertFile, tlsKeyFile)
		} else {
			log.Printf("HTTP server is listening on %s", httpAddress)
			err = server.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	var serveErr error
	select {
	case err := <-serverErrors:
		log.Printf("run HTTP server: %v", err)
		serveErr = err
	case <-ctx.Done():
		log.Println("shutdown signal received")
	}

	websocketsClosed := realtimeHub.Close()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf(
			"shutdown HTTP server: %v",
			err,
		)
	}
	select {
	case <-websocketsClosed:
	case <-shutdownCtx.Done():
		log.Print("WebSocket shutdown deadline reached")
	}
	if serveErr != nil {
		os.Exit(1)
	}
}

func validProductionSecret(value string, minLength int) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return len(value) >= minLength &&
		!strings.HasPrefix(value, "local-development-") &&
		!strings.HasPrefix(value, "replace-")
}

func durationFromEnvironment(name string, fallback time.Duration) time.Duration {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}

	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		log.Fatalf("%s must be a positive Go duration", name)
	}

	return duration
}
