//покрытие тестами на конкурентность сделано с использованием ИИ-технологий

package main

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
)

const defaultTestDSN = "host=localhost port=5432 user=alvarise password=YYy6sy2n dbname=mydb sslmode=disable"

// testDB подключается к PostgreSQL. Без доступной БД тесты пропускаются.
func testDB(tb testing.TB) *sql.DB {
	tb.Helper()

	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		dsn = defaultTestDSN
	}

	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		tb.Fatalf("не удалось создать подключение: %v", err)
	}
	// Пул ниже max_connections PostgreSQL (по умолчанию 100).
	conn.SetMaxOpenConns(40)
	conn.SetMaxIdleConns(40)

	if err := conn.Ping(); err != nil {
		conn.Close()
		tb.Skipf("PostgreSQL недоступен: %v", err)
	}

	if _, err := conn.Exec(`CREATE TABLE IF NOT EXISTS public.wallets (
		id UUID PRIMARY KEY,
		balance BIGINT NOT NULL DEFAULT 0
	)`); err != nil {
		conn.Close()
		tb.Fatalf("не удалось создать таблицу wallets: %v", err)
	}

	tb.Cleanup(func() { conn.Close() })
	return conn
}

func newUUID(tb testing.TB) string {
	tb.Helper()

	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		tb.Fatalf("не удалось сгенерировать UUID: %v", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func createWallet(tb testing.TB, conn *sql.DB, balance int64) string {
	tb.Helper()

	id := newUUID(tb)
	if _, err := conn.Exec(`INSERT INTO public.wallets (id, balance) VALUES ($1, $2)`, id, balance); err != nil {
		tb.Fatalf("не удалось создать кошелёк: %v", err)
	}
	tb.Cleanup(func() {
		_, _ = conn.Exec(`DELETE FROM public.wallets WHERE id = $1`, id)
	})
	return id
}

func walletBalance(tb testing.TB, conn *sql.DB, id string) int64 {
	tb.Helper()

	var balance int64
	if err := conn.QueryRow(`SELECT balance FROM public.wallets WHERE id = $1`, id).Scan(&balance); err != nil {
		tb.Fatalf("не удалось прочитать баланс: %v", err)
	}
	return balance
}

func testServer(tb testing.TB, conn *sql.DB) *httptest.Server {
	tb.Helper()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	registerRoutes(router, conn)

	srv := httptest.NewServer(router)
	tb.Cleanup(srv.Close)
	return srv
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        200,
			MaxIdleConnsPerHost: 200,
			MaxConnsPerHost:     200,
		},
	}
}

func postChange(client *http.Client, baseURL, walletID, operation string, amount int64) (int, error) {
	body := fmt.Sprintf(`{"wallet_id":%q,"operation_type":%q,"amount":%d}`, walletID, operation, amount)
	resp, err := client.Post(baseURL+"/wallets/change", "application/json", strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

// runConcurrent шлёт total запросов через workers параллельных клиентов
// и считает ответы по категориям.
func runConcurrent(t *testing.T, srv *httptest.Server, walletID, operation string, amount int64, total, workers int) (ok, conflict, other int64, elapsed time.Duration) {
	t.Helper()

	client := newHTTPClient()
	jobs := make(chan struct{})
	var (
		okN, conflictN, otherN atomic.Int64
		wg                     sync.WaitGroup
	)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				status, err := postChange(client, srv.URL, walletID, operation, amount)
				switch {
				case err != nil:
					otherN.Add(1)
				case status == http.StatusOK:
					okN.Add(1)
				case status == http.StatusUnprocessableEntity:
					conflictN.Add(1)
				default:
					otherN.Add(1)
				}
			}
		}()
	}

	start := time.Now()
	for i := 0; i < total; i++ {
		jobs <- struct{}{}
	}
	close(jobs)
	wg.Wait()

	return okN.Load(), conflictN.Load(), otherN.Load(), time.Since(start)
}

// 1000 параллельных пополнений по 1 не должны терять обновления.
func TestConcurrentDeposits(t *testing.T) {
	conn := testDB(t)
	srv := testServer(t, conn)
	const (
		total   = 1000
		workers = 100
	)
	id := createWallet(t, conn, 0)

	ok, conflict, other, elapsed := runConcurrent(t, srv, id, operationDeposit, 1, total, workers)
	if other != 0 || conflict != 0 || ok != total {
		t.Fatalf("успешных %d, конфликтных %d, прочих %d; ожидалось %d/0/0", ok, conflict, other, total)
	}
	if got := walletBalance(t, conn, id); got != total {
		t.Fatalf("баланс %d, ожидался %d (потерянные обновления)", got, total)
	}

	t.Logf("1000 DEPOSIT за %s (%.0f RPS)", elapsed.Round(time.Millisecond), float64(total)/elapsed.Seconds())
}

// 1000 списаний по 1 при балансе 500: ровно 500 успешны, минуса быть не может.
func TestConcurrentWithdrawLimit(t *testing.T) {
	conn := testDB(t)
	srv := testServer(t, conn)
	const (
		startBalance = 500
		total        = 1000
		workers      = 100
	)
	id := createWallet(t, conn, startBalance)

	ok, conflict, other, elapsed := runConcurrent(t, srv, id, operationWithdraw, 1, total, workers)
	if other != 0 {
		t.Fatalf("неожиданных ответов: %d", other)
	}
	if ok != startBalance {
		t.Fatalf("успешных списаний %d, ожидалось %d", ok, startBalance)
	}
	if conflict != total-startBalance {
		t.Fatalf("отклонённых %d, ожидалось %d", conflict, total-startBalance)
	}
	if got := walletBalance(t, conn, id); got != 0 {
		t.Fatalf("баланс %d, ожидался 0 (уход в минус)", got)
	}

	t.Logf("1000 WITHDRAW за %s (%.0f RPS)", elapsed.Round(time.Millisecond), float64(total)/elapsed.Seconds())
}

// Пропускная способность на одном кошельке: 1000 запросов должны
// пройти без ошибок. Порог RPS зависит от железа и fsync PostgreSQL,
// поэтому выводится как метрика, а не жёсткое требование.
func TestThroughput1000RPS(t *testing.T) {
	conn := testDB(t)
	srv := testServer(t, conn)
	const (
		total   = 1000
		workers = 100
	)
	id := createWallet(t, conn, 0)

	ok, conflict, other, elapsed := runConcurrent(t, srv, id, operationDeposit, 1, total, workers)
	if other != 0 || conflict != 0 || ok != total {
		t.Fatalf("успешных %d, конфликтных %d, прочих %d; ожидалось %d/0/0", ok, conflict, other, total)
	}
	if got := walletBalance(t, conn, id); got != total {
		t.Fatalf("баланс %d, ожидался %d", got, total)
	}

	rps := float64(total) / elapsed.Seconds()
	t.Logf("пропускная способность: %.0f RPS (%d запросов за %s)", rps, total, elapsed.Round(time.Millisecond))
	if rps < 1000 {
		t.Logf("ниже 1000 RPS: влияет fsync/synchronous_commit PostgreSQL (попробуйте synchronous_commit=off)")
	}
}

// Бенчмарк: go test -bench BenchmarkWalletChangeParallel -run '^$' -benchtime=5s
func BenchmarkWalletChangeParallel(b *testing.B) {
	conn := testDB(b)
	srv := testServer(b, conn)
	id := createWallet(b, conn, 0)
	client := newHTTPClient()

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			status, err := postChange(client, srv.URL, id, operationDeposit, 1)
			if err != nil {
				b.Errorf("запрос: %v", err)
				return
			}
			if status != http.StatusOK {
				b.Errorf("статус %d", status)
				return
			}
		}
	})
	b.StopTimer()

	if elapsed := b.Elapsed().Seconds(); elapsed > 0 {
		b.ReportMetric(float64(b.N)/elapsed, "req/s")
	}
}
