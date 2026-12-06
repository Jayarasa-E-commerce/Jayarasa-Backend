package handlers

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"jayarasa-backend/models"
	"jayarasa-backend/productphotos"
	"jayarasa-backend/repositories"
)

var (
	catalogSlug  = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	catalogPrice = regexp.MustCompile(`^[0-9]{1,10}(?:\.[0-9]{1,2})?$`)
)

type CatalogHandler[Input, Record any] struct {
	repository repositories.CatalogResource[Input, Record]
	validate   func(*Input) (active *bool, valid bool)
}

func NewAdminCategoryHandler(repository repositories.CatalogResource[models.CategoryInput, models.Category]) *CatalogHandler[models.CategoryInput, models.Category] {
	return &CatalogHandler[models.CategoryInput, models.Category]{repository, func(input *models.CategoryInput) (*bool, bool) {
		return input.IsActive, normalizeCatalogName(&input.Name) && catalogSlug.MatchString(input.Slug) && validCatalogText(input.Description)
	}}
}

func NewAdminPackageSizeHandler(repository repositories.CatalogResource[models.PackageSizeInput, models.PackageSize]) *CatalogHandler[models.PackageSizeInput, models.PackageSize] {
	return &CatalogHandler[models.PackageSizeInput, models.PackageSize]{repository, func(input *models.PackageSizeInput) (*bool, bool) {
		return input.IsActive, normalizeCatalogName(&input.Name)
	}}
}

func NewAdminProductHandler(repository repositories.CatalogResource[models.ProductInput, models.Product], photos *productphotos.Store) *CatalogHandler[models.ProductInput, models.Product] {
	return &CatalogHandler[models.ProductInput, models.Product]{repository, func(input *models.ProductInput) (*bool, bool) {
		return input.IsActive, normalizeCatalogName(&input.Name) && catalogSlug.MatchString(input.Slug) &&
			validCatalogText(input.Description) && (input.ImageURL.URL == nil || photos.Has(*input.ImageURL.URL))
	}}
}

func NewAdminProductVariantHandler(repository repositories.CatalogResource[models.ProductVariantInput, models.ProductVariant]) *CatalogHandler[models.ProductVariantInput, models.ProductVariant] {
	return &CatalogHandler[models.ProductVariantInput, models.ProductVariant]{repository, func(input *models.ProductVariantInput) (*bool, bool) {
		return input.IsActive, catalogPrice.MatchString(input.Price)
	}}
}

func NewAdminSupplierHandler(repository repositories.CatalogResource[models.SupplierInput, models.Supplier]) *CatalogHandler[models.SupplierInput, models.Supplier] {
	return &CatalogHandler[models.SupplierInput, models.Supplier]{repository, func(input *models.SupplierInput) (*bool, bool) {
		return input.IsActive, normalizeCatalogName(&input.Name) && validCatalogText(input.Phone, input.Email, input.Materials)
	}}
}

func (h *CatalogHandler[Input, Record]) List(c *gin.Context) {
	limit, offset, ok := parsePage(c)
	if !ok {
		return
	}
	records, err := h.repository.List(c.Request.Context(), limit, offset)
	if err != nil {
		catalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": records})
}

func (h *CatalogHandler[Input, Record]) Get(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	record, err := h.repository.Get(c.Request.Context(), id)
	if err != nil {
		catalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": record})
}

func (h *CatalogHandler[Input, Record]) Create(c *gin.Context) {
	input, ok := h.bind(c, false)
	if !ok {
		return
	}
	record, err := h.repository.Create(c.Request.Context(), input)
	if err != nil {
		catalogError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": record})
}

func (h *CatalogHandler[Input, Record]) Replace(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	input, ok := h.bind(c, true)
	if !ok {
		return
	}
	record, err := h.repository.Replace(c.Request.Context(), id, input)
	if err != nil {
		catalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": record})
}

func (h *CatalogHandler[Input, Record]) bind(c *gin.Context, replacing bool) (Input, bool) {
	var input Input
	if !bindRequest(c, &input, "Invalid catalog entry") {
		return input, false
	}
	active, valid := h.validate(&input)
	if !valid {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid catalog entry"})
		return input, false
	}
	if replacing && active == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "is_active is required when replacing a catalog entry"})
		return input, false
	}
	return input, true
}

func normalizeCatalogName(name *string) bool {
	*name = strings.TrimSpace(*name)
	return *name != "" && !strings.ContainsRune(*name, 0)
}

func validCatalogText(fields ...*string) bool {
	for _, field := range fields {
		if field != nil && strings.ContainsRune(*field, 0) {
			return false
		}
	}
	return true
}

func catalogError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Catalog entry not found"})
	case errors.Is(err, repositories.ErrCatalogDuplicate), errors.Is(err, repositories.ErrCatalogReference):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Catalog request failed"})
	}
}
