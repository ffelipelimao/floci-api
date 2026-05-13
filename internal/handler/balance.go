package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) Balance(c *gin.Context) {
	bal, err := h.balance.Execute(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"balance": bal})
}
