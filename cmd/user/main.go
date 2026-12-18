package main

import (
	"context"
	"golang-microservice-practice/internal/middleware"
	"golang-microservice-practice/internal/payloadcrypto"
	"golang-microservice-practice/internal/storage"
	"golang-microservice-practice/internal/user"
	routes "golang-microservice-practice/internal/user"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "golang-microservice-practice/docs/user" // registers the generated spec (the _ means "import only for its side effect")

	firebase "firebase.google.com/go/v4"
	"github.com/gofiber/contrib/v3/swaggo"
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// @title           HomeFix User Service API
// @version         1.0
// @description     Accounts: register, login/logout, "who am I", the Firebase token for the notification bell, and the admin user lists.
// @description     Auth: POST /auth/login sets the "jwt" HttpOnly cookie; the browser sends it automatically (also to the booking and catalog services).
// @description     No cookie → 401. Routes marked "admin only" give 403 to normal users.
// @description     Payload encryption: every request must be a JWE (Content-Type application/jose) or carry an X-Enc-Envelope header; responses are JWE. "Try it out" only works with ENC_REQUIRED=false (development).
// @host            localhost:3003
// @BasePath        /

func main() {
	if err := godotenv.Load(); err != nil {
		log.Fatal("Error loading .env ", err)
	}

	// create a postgres connection pool
	pool, err := pgxpool.New(context.Background(), "postgres://homefix:homefix@localhost:5435/homefix?sslmode=disable")
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	secret := []byte(os.Getenv("JWT_SECRET"))

	authMiddleware := middleware.AuthMiddleware(secret)

	// FIREBASE: same setup as the notification service. The key file comes from
	// GOOGLE_APPLICATION_CREDENTIALS; we need it to sign Firebase custom tokens.
	firebaseApp, err := firebase.NewApp(context.Background(), &firebase.Config{
		ProjectID: os.Getenv("FIREBASE_PROJECT_ID"),
	})
	if err != nil {
		log.Fatal("firebase init: ", err)
	}
	firebaseAuth, err := firebaseApp.Auth(context.Background())
	if err != nil {
		log.Fatal("firebase auth init: ", err)
	}

	// PAYLOAD ENCRYPTION: load the private key once at startup.
	// No key = refuse to start, so we never run without it by accident.
	encKey, kid, err := payloadcrypto.LoadPrivateKey(os.Getenv("ENC_PRIVATE_KEY_PATH"))
	if err != nil {
		log.Fatal("payload key: ", err)
	}

	// LOAD MAILER SECRETS
	resendKey := os.Getenv("RESEND_API_KEY")
	emailFrom := os.Getenv("EMAIL_FROM")
	if resendKey == "" || emailFrom == "" {
		log.Fatal("RESEND_API_KEY and EMAIL_FROM must be set in .env")
	}
	appBaseURL := os.Getenv("APP_BASE_URL")
	if appBaseURL == "" {
		appBaseURL = "http://localhost:3000"
	}

	gcsStore, err := storage.NewGCSStore(context.Background(), os.Getenv("GCS_BUCKET_NAME"))
	if err != nil {
		log.Fatal("gcs storage: ", err)
	}
	defer gcsStore.Close()

	repo := user.NewUserRepository(pool)
	mailer := user.NewResendMailer(resendKey, emailFrom)
	resetDispatcher := user.NewResetDispatcher(4, 100, repo, mailer, appBaseURL)

	// MFA key
	mfaKey, err := user.LoadMFAKeyFromEnv()
	if err != nil {
		log.Fatal("mfa key:", err)
	}

	handler := user.UserHandler{
		Repo:            repo,
		JWTSecret:       secret,
		FirebaseAuth:    firebaseAuth,
		JWKS:            payloadcrypto.PublicJWKS(encKey, kid),
		ResetDispatcher: resetDispatcher,
		Store:           gcsStore,
		MediaTTL:        storage.DownloadTTLFromEnv(),
		MFAkey:          mfaKey,
	}

	// create fiber app with reverse-proxy IP trust config
	app := fiber.New(middleware.FiberConfigFromEnv())

	// PAYLOAD ENCRYPTION: every request must carry a JWE envelope,
	// except /auth/jwks and /swagger (the middleware skips those).
	// ENC_REQUIRED=false also lets plain requests through (development only).
	required, err := payloadcrypto.RequiredFromEnv()
	if err != nil {
		log.Fatal("payload encryption: ", err)
	}
	guard := payloadcrypto.NewReplayGuard(2 * time.Minute)
	app.Use(middleware.PayloadEncryption(encKey, kid, required, guard))

	// Swagger UI at http://localhost:3003/swagger/index.html
	// After changing a godoc comment, regenerate from the project root:
	//   swag init -d cmd/user,internal/user -g main.go -o docs/user
	app.Get("/swagger/*", swaggo.HandlerDefault)

	routes.UserRoutes(app, &handler, authMiddleware)

	// we need to run app.Listen in a go routine so it does not block resetDispatcher.Shutdown
	// main can wait for Ctrl+C / SIGTERM
	go func() {
		if err := app.Listen(":3003"); err != nil {
			log.Println("user server stopped:", err)
		}
	}()

	// we create a sigCtx, ctx that will be marked done when signals that we send in this case its SIGINT and SIGTERM arrives
	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// wait here until the context is cancelled
	<-sigCtx.Done()

	log.Println("shutting down user service")

	// shutdown fiber
	shutDownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	app.ShutdownWithContext(shutDownCtx)

	// shutdown dispatcher
	resetDispatcher.Shutdown()

}
