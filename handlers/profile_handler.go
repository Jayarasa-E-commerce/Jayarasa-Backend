package handlers

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"jayarasa-backend/middleware"
	"jayarasa-backend/models"
	"jayarasa-backend/repositories"
)

type ProfileHandler struct {
	users *repositories.UserRepository
}

func NewProfileHandler(users *repositories.UserRepository) *ProfileHandler {
	return &ProfileHandler{users: users}
}

func (h *ProfileHandler) Get(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"data": middleware.CurrentUser(c)})
}

func (h *ProfileHandler) Update(c *gin.Context) {
	var input models.ProfileUpdate
	if !bindRequest(c, &input, "Enter valid profile details") {
		return
	}
	if input.FullName == nil && input.Phone == nil && input.DeliveryAddress == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Provide a full name, phone number, or delivery address to update"})
		return
	}
	if !trimProfileText(input.FullName, 150) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid full name of up to 150 characters"})
		return
	}
	if !trimProfileText(input.DeliveryAddress, 1000) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid delivery address of up to 1,000 characters"})
		return
	}
	if input.Phone != nil {
		phone := normalizeDeliveryPhone(*input.Phone)
		if phone == "" && strings.TrimSpace(*input.Phone) != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid Sri Lankan phone number, such as 077 123 4567"})
			return
		}
		*input.Phone = phone
	}

	user, err := h.users.UpdateProfile(c.Request.Context(), middleware.CurrentUser(c).ID, input)
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Profile not found"})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save profile details"})
	default:
		c.JSON(http.StatusOK, gin.H{"data": user})
	}
}

func trimProfileText(value *string, max int) bool {
	if value == nil {
		return true
	}
	*value = strings.TrimSpace(*value)
	return utf8.RuneCountInString(*value) <= max && !strings.ContainsRune(*value, 0)
}
