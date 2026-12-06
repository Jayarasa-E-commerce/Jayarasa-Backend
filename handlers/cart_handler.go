package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"jayarasa-backend/middleware"
	"jayarasa-backend/repositories"
)

type CartHandler struct {
	carts *repositories.CartRepository
}

func NewCartHandler(carts *repositories.CartRepository) *CartHandler {
	return &CartHandler{carts: carts}
}

func (h *CartHandler) Get(c *gin.Context) {
	cart, err := h.carts.Get(c.Request.Context(), middleware.CurrentUser(c).ID)
	if err != nil {
		cartError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": cart})
}

func (h *CartHandler) Add(c *gin.Context) {
	var input struct {
		VariantID string `json:"product_variant_id" binding:"required,uuid"`
		Quantity  int32  `json:"quantity" binding:"min=1"`
	}
	if !bindRequest(c, &input, "A product_variant_id UUID and positive quantity are required") {
		return
	}
	item, err := h.carts.Add(c.Request.Context(), middleware.CurrentUser(c).ID, input.VariantID, input.Quantity)
	if err != nil {
		cartError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (h *CartHandler) SetQuantity(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	var input struct {
		Quantity int32 `json:"quantity" binding:"min=1"`
	}
	if !bindRequest(c, &input, "Quantity must be a positive integer") {
		return
	}
	item, err := h.carts.SetQuantity(c.Request.Context(), middleware.CurrentUser(c).ID, id, input.Quantity)
	if err != nil {
		cartError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (h *CartHandler) Remove(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	if err := h.carts.Remove(c.Request.Context(), middleware.CurrentUser(c).ID, id); err != nil {
		cartError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func parsePathID(c *gin.Context) (string, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return "", false
	}
	return id.String(), true
}

func bindRequest(c *gin.Context, dest any, errorMessage string) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(dest); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": errorMessage})
		return false
	}
	return true
}

func cartError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Cart item not found"})
	case errors.Is(err, repositories.ErrVariantUnavailable):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Cart request failed"})
	}
}
