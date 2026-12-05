package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"my-gin-app/db"
)

const (
	operationDeposit  = "DEPOSIT"
	operationWithdraw = "WITHDRAW"
)

type changeBalanceRequest struct {
	WalletID      string `json:"wallet_id" binding:"required,uuid"`
	OperationType string `json:"operation_type" binding:"required,oneof=DEPOSIT WITHDRAW"`
	Amount        int64  `json:"amount" binding:"required,gt=0"`
}

type changeBalanceResponse struct {
	WalletID      string `json:"wallet_id"`
	OperationType string `json:"operation_type"`
	Amount        int64  `json:"amount"`
	Balance       int64  `json:"balance"`
}

type walletView struct {
	WalletID string `json:"wallet_id"`
	Balance  int64  `json:"balance"`
}

type walletHandler struct {
	db *sql.DB
}

func (h *walletHandler) listWallets(c *gin.Context) {
	wallets, err := db.New(h.db).ListWallets(c.Request.Context())
	if err != nil {
		log.Printf("ошибка получения списка кошельков: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Внутренняя ошибка сервера"})
		return
	}

	views := make([]walletView, 0, len(wallets))
	for _, w := range wallets {
		views = append(views, walletView{WalletID: w.ID, Balance: w.Balance})
	}

	c.JSON(http.StatusOK, gin.H{"wallets": views})
}

func (h *walletHandler) changeBalance(c *gin.Context) {
	var req changeBalanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Некорректные данные запроса",
			"details": err.Error(),
		})
		return
	}

	ctx := c.Request.Context()
	queries := db.New(h.db)

	var (
		wallet db.Wallet
		err    error
	)

	switch req.OperationType {
	case operationDeposit:
		wallet, err = queries.DepositWallet(ctx, db.DepositWalletParams{
			ID:      req.WalletID,
			Balance: req.Amount,
		})
	case operationWithdraw:
		wallet, err = queries.WithdrawWallet(ctx, db.WithdrawWalletParams{
			ID:      req.WalletID,
			Balance: req.Amount,
		})
	}

	if errors.Is(err, sql.ErrNoRows) {
		if req.OperationType == operationWithdraw {
			_, getErr := queries.GetWallet(ctx, req.WalletID)
			switch {
			case getErr == nil:
				c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "Недостаточно средств на счете"})
				return
			case errors.Is(getErr, sql.ErrNoRows):
				c.JSON(http.StatusNotFound, gin.H{"error": "Кошелек не найден"})
				return
			default:
				log.Printf("ошибка получения кошелька: %v\n", getErr)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Внутренняя ошибка сервера"})
				return
			}
		}

		c.JSON(http.StatusNotFound, gin.H{"error": "Кошелек не найден"})
		return
	}

	if err != nil {
		if strings.Contains(err.Error(), "out of range") {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "Переполнение баланса"})
			return
		}
		log.Printf("ошибка изменения баланса: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Внутренняя ошибка сервера"})
		return
	}

	c.JSON(http.StatusOK, changeBalanceResponse{
		WalletID:      req.WalletID,
		OperationType: req.OperationType,
		Amount:        req.Amount,
		Balance:       wallet.Balance,
	})
}
