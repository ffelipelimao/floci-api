package handler

import (
	"github.com/gin-gonic/gin"

	"floci-api/internal/usecases"
)

type Handler struct {
	income  *usecases.Income
	outcome *usecases.Outcome
	balance *usecases.Balance
}

func New(income *usecases.Income, outcome *usecases.Outcome, balance *usecases.Balance) *Handler {
	return &Handler{income: income, outcome: outcome, balance: balance}
}

func (h *Handler) Router() *gin.Engine {
	r := gin.Default()
	r.POST("/income", h.Income)
	r.POST("/outcome", h.Outcome)
	r.GET("/balance", h.Balance)
	return r
}
