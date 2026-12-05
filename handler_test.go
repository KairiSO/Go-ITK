package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGetEnv(t *testing.T) {
	if got := getEnv("TEST_UNSET_VAR_12345", "default"); got != "default" {
		t.Errorf("getEnv без переменной = %q, ожидалось %q", got, "default")
	}

	t.Setenv("TEST_SET_VAR", "value")
	if got := getEnv("TEST_SET_VAR", "default"); got != "value" {
		t.Errorf("getEnv с переменной = %q, ожидалось %q", got, "value")
	}
}

// Тесты валидации не требуют БД: невалидный запрос отклоняется
// до обращения к базе.
func TestChangeBalanceInvalidRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.POST("/wallets/change", (&walletHandler{}).changeBalance)

	cases := []struct {
		name string
		body string
	}{
		{"пустое тело", `{}`},
		{"битый JSON", `{`},
		{"неверный UUID", `{"wallet_id":"not-a-uuid","operation_type":"DEPOSIT","amount":10}`},
		{"неверный тип операции", `{"wallet_id":"550e8400-e29b-41d4-a716-446655440001","operation_type":"TRANSFER","amount":10}`},
		{"нулевая сумма", `{"wallet_id":"550e8400-e29b-41d4-a716-446655440001","operation_type":"DEPOSIT","amount":0}`},
		{"отрицательная сумма", `{"wallet_id":"550e8400-e29b-41d4-a716-446655440001","operation_type":"DEPOSIT","amount":-5}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/wallets/change", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)

			if w.Code != http.StatusBadRequest {
				t.Errorf("статус %d, ожидался 400 (тело: %s)", w.Code, w.Body.String())
			}
		})
	}
}

func TestIndexPage(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerRoutes(router, nil)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("статус %d, ожидался 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Изменение баланса") {
		t.Errorf("страница не содержит ожидаемый заголовок")
	}
}
