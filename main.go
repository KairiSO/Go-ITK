package main

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
)

//go:embed web/index.html
var indexHTML []byte

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

// registerRoutes регистрирует все HTTP-маршруты приложения.
func registerRoutes(router *gin.Engine, conn *sql.DB) {
	handler := &walletHandler{db: conn}

	router.GET("/", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
	})
	router.GET("/wallets", handler.listWallets)
	router.POST("/wallets/change", handler.changeBalance)
}

func main() {
	host := getEnv("DB_HOST", "localhost")
	port := getEnv("DB_PORT", "5432")
	user := getEnv("DB_USER", "alvarise")
	password := getEnv("DB_PASSWORD", "YYy6sy2n")
	dbname := getEnv("DB_NAME", "mydb")

	psqlInfo := "host=" + host + " port=" + port + " user=" + user +
		" password=" + password + " dbname=" + dbname + " sslmode=disable"

	conn, err := sql.Open("postgres", psqlInfo)
	if err != nil {
		log.Fatalf("Ошибка подключения к базе данных: %v\n", err)
	}
	defer conn.Close()

	if err := conn.Ping(); err != nil {
		log.Fatalf("Ошибка пинга базы данных: %v\n", err)
	}
	log.Println("Подключено к бд")

	router := gin.Default()
	registerRoutes(router, conn)

	httpPort := getEnv("APP_PORT", "8080")
	srv := &http.Server{
		Addr:    ":" + httpPort,
		Handler: router,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Ошибка HTTP-сервера: %v\n", err)
		}
	}()
	log.Printf("HTTP-сервер запущен на порту %s\n", httpPort)

	// Корректно завершаем работу по SIGINT/SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("Ошибка остановки HTTP-сервера: %v\n", err)
	}
	log.Println("HTTP-сервер остановлен")
}
