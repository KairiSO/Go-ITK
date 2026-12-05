package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"my-gin-app/db"
	"os"

	_ "github.com/lib/pq"
)

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func main() {
	host := getEnv("DB_HOST", "localhost")
	port := getEnv("DB_PORT", "5432")
	user := getEnv("DB_USER", "alvarise")
	password := getEnv("DB_PASSWORD", "YYy6sy2n")
	dbname := getEnv("DB_NAME", "mydb")

	psqlInfo := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable", host, port, user, password, dbname)

	conn, err := sql.Open("postgres", psqlInfo)
	if err != nil {
		log.Fatalf("Ошибка подключения к базе данных: %v\n", err)
	}
	defer conn.Close()

	err = conn.Ping()
	if err != nil {
		log.Fatalf("Ошибка пинга данных: %v\n", err)
	}
	fmt.Println("Подключено к бд")

	queries := db.New(conn)

	walletID := "550e8400-e29b-41d4-a716-446655440001"
	newBalance := int64(12000)

	params := db.UpdateWalletBalanceParams{
		ID:      walletID,
		Balance: newBalance,
	}

	wallet, err := queries.GetWallet(context.Background(), walletID)
	if err != nil {
		log.Fatalf("Ошибка получения кошелька: %v\n", err)
	}
	fmt.Printf("Счет: %s\nБаланс: %d\n", wallet.ID, wallet.Balance)

	err = queries.UpdateWalletBalance(context.Background(), params)
	if err != nil {
		log.Fatalf("ошибка при обновлеении")
	}

	updateWallet, err := queries.GetWallet(context.Background(), walletID)
	if err != nil {
		log.Fatalf("ошибка при получении обновленного кошелька")
	}
	fmt.Printf("Новый баланс %d\n", updateWallet.Balance)
}
