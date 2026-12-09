package handlers

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"jayarasa-backend/middleware"
	"jayarasa-backend/models"
	"jayarasa-backend/repositories"
)

var sriLankanPhone = regexp.MustCompile(`^(?:\+94|0)([1-9][0-9]{8})$`)
var phoneSeparators = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")

type OrderHandler struct {
	orders *repositories.OrderRepository
}

func NewOrderHandler(orders *repositories.OrderRepository) *OrderHandler {
	return &OrderHandler{orders: orders}
}

func (h *OrderHandler) Checkout(c *gin.Context) {
	key, err := uuid.Parse(c.GetHeader("Idempotency-Key"))
	if err != nil || key == uuid.Nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key must be a UUID"})
		return
	}
	var input struct {
		CustomerName    string `json:"customer_name"`
		Phone           string `json:"phone"`
		DeliveryAddress string `json:"delivery_address"`
	}
	if !bindRequest(c, &input, "A customer_name, phone, and delivery_address are required") {
		return
	}
	name := strings.TrimSpace(input.CustomerName)
	address := strings.TrimSpace(input.DeliveryAddress)
	phone := normalizeDeliveryPhone(input.Phone)
	if name == "" || utf8.RuneCountInString(name) > 150 || address == "" || phone == "" ||
		strings.ContainsRune(name, 0) || strings.ContainsRune(address, 0) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "A name (up to 150 characters), valid Sri Lankan phone, and delivery address are required"})
		return
	}
	order, created, err := h.orders.Checkout(c.Request.Context(), middleware.CurrentUser(c).ID, key.String(), models.CheckoutDetails{
		CustomerName: name, Phone: phone, DeliveryAddress: address,
	})
	if err != nil {
		orderError(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		c.Header("Location", "/api/orders/"+order.ID)
	}
	c.JSON(status, gin.H{"data": order})
}

func normalizeDeliveryPhone(value string) string {
	match := sriLankanPhone.FindStringSubmatch(phoneSeparators.Replace(strings.TrimSpace(value)))
	if len(match) == 0 {
		return ""
	}
	return "+94" + match[1]
}

func (h *OrderHandler) List(c *gin.Context) {
	orders, err := h.orders.List(c.Request.Context(), middleware.CurrentUser(c).ID)
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": orders})
}

func (h *OrderHandler) Get(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	order, err := h.orders.Get(c.Request.Context(), middleware.CurrentUser(c).ID, id)
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": order})
}

func (h *OrderHandler) Track(c *gin.Context) {
	reference := strings.TrimSpace(c.Query("reference"))
	customerID := middleware.CurrentUser(c).ID
	ctx := c.Request.Context()
	var order models.OrderDetail
	var err error
	if id, parseErr := uuid.Parse(reference); parseErr == nil {
		order, err = h.orders.Get(ctx, customerID, id.String())
	} else {
		if reference == "" || !utf8.ValidString(reference) || strings.ContainsRune(reference, 0) || utf8.RuneCountInString(reference) > 30 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid order number or ID."})
			return
		}
		order, err = h.orders.GetByNumber(ctx, customerID, reference)
	}
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": order})
}

func orderError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Order not found"})
	case errors.Is(err, repositories.ErrEmptyCart), errors.Is(err, repositories.ErrVariantUnavailable),
		errors.Is(err, repositories.ErrCheckoutKeyReuse), errors.Is(err, repositories.ErrOrderTotalLimit),
		errors.Is(err, repositories.ErrOrderTransition), errors.Is(err, repositories.ErrStockRange):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Order request failed"})
	}
}
