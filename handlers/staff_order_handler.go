package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"jayarasa-backend/middleware"
	"jayarasa-backend/models"
)

func (h *OrderHandler) ListForStaff(c *gin.Context) {
	limit, offset, ok := parsePage(c)
	if !ok {
		return
	}
	status := c.Query("status")
	if status != "" && status != models.OrderPending && status != models.OrderCancelled && models.FulfillmentPrevious(status) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid order status"})
		return
	}
	orders, err := h.orders.ListForStaff(c.Request.Context(), status, limit, offset)
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": orders})
}

func (h *OrderHandler) GetForStaff(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	order, err := h.orders.GetForStaff(c.Request.Context(), id)
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": order})
}

func (h *OrderHandler) AdvanceFulfillment(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	var input struct {
		Status string `json:"status" binding:"required"`
	}
	if !bindRequest(c, &input, "An order status is required") {
		return
	}
	if models.FulfillmentPrevious(input.Status) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid fulfillment status"})
		return
	}
	order, err := h.orders.AdvanceFulfillment(c.Request.Context(), id, input.Status)
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": order})
}

func (h *OrderHandler) Cancel(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	order, err := h.orders.Cancel(c.Request.Context(), id, middleware.CurrentUser(c).ID)
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": order})
}
