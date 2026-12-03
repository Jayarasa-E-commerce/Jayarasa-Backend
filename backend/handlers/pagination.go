package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func parsePage(c *gin.Context) (limit int32, offset int64, ok bool) {
	page, pageErr := strconv.ParseInt(c.DefaultQuery("page", "1"), 10, 32)
	size, sizeErr := strconv.ParseInt(c.DefaultQuery("limit", "25"), 10, 32)
	if pageErr != nil || sizeErr != nil || page < 1 || size < 1 || size > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "page must be positive and limit must be between 1 and 100"})
		return 0, 0, false
	}
	return int32(size), (page - 1) * size, true
}
