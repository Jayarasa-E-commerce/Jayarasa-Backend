package handlers

import (
	"net/http"

	"jayarasa-backend/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type PackageSizeHandler struct {
	packageSizeService *services.PackageSizeService
}

func NewPackageSizeHandler(
	packageSizeService *services.PackageSizeService,
) *PackageSizeHandler {
	return &PackageSizeHandler{
		packageSizeService: packageSizeService,
	}
}

func (h *PackageSizeHandler) GetActivePackageSizes(c *gin.Context) {
	packageSizes, err := h.packageSizeService.GetActivePackageSizes(
		c.Request.Context(),
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve package sizes",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": packageSizes,
	})
}

func (h *PackageSizeHandler) GetPackageSizeByID(c *gin.Context) {
	id := c.Param("id")

	if _, err := uuid.Parse(id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid package size ID",
		})
		return
	}

	packageSize, err := h.packageSizeService.GetPackageSizeByID(
		c.Request.Context(),
		id,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve package size",
		})
		return
	}

	if packageSize == nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Package size not found",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": packageSize,
	})
}
