package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"jayarasa-backend/middleware"
	"jayarasa-backend/repositories"
)

type InventoryHandler struct {
	inventory *repositories.InventoryRepository
}

func NewInventoryHandler(inventory *repositories.InventoryRepository) *InventoryHandler {
	return &InventoryHandler{inventory: inventory}
}

func (h *InventoryHandler) List(c *gin.Context) {
	limit, offset, ok := parsePage(c)
	if !ok {
		return
	}
	variantID := c.Query("product_variant_id")
	if variantID != "" {
		id, err := uuid.Parse(variantID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid product variant ID"})
			return
		}
		variantID = id.String()
	}
	adjustments, err := h.inventory.List(c.Request.Context(), variantID, limit, offset)
	if err != nil {
		inventoryError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": adjustments})
}

func (h *InventoryHandler) Adjust(c *gin.Context) {
	key, err := uuid.Parse(c.GetHeader("Idempotency-Key"))
	if err != nil || key == uuid.Nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key must be a UUID"})
		return
	}
	var input struct {
		VariantID string `json:"product_variant_id" binding:"required,uuid"`
		Quantity  int32  `json:"quantity" binding:"required"`
		Type      string `json:"adjustment_type" binding:"required,oneof=RESTOCK ADJUSTMENT DAMAGED EXPIRED"`
		Reason    string `json:"reason" binding:"max=1000"`
	}
	if !bindRequest(c, &input, "A product_variant_id, nonzero quantity, and valid adjustment_type are required") {
		return
	}
	if strings.ContainsRune(input.Reason, 0) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid adjustment reason"})
		return
	}
	if (input.Type == "RESTOCK" && input.Quantity < 0) ||
		((input.Type == "DAMAGED" || input.Type == "EXPIRED") && input.Quantity > 0) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "RESTOCK requires a positive quantity; DAMAGED and EXPIRED require a negative quantity"})
		return
	}
	adjustment, created, err := h.inventory.Adjust(c.Request.Context(), middleware.CurrentUser(c).ID, key.String(),
		input.VariantID, input.Quantity, input.Type, strings.TrimSpace(input.Reason))
	if err != nil {
		inventoryError(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, gin.H{"data": adjustment})
}

func inventoryError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Product variant not found"})
	case errors.Is(err, repositories.ErrStockRange), errors.Is(err, repositories.ErrInventoryKeyReuse):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Inventory request failed"})
	}
}
