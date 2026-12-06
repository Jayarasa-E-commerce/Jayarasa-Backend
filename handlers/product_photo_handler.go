package handlers

import (
	"errors"
	"io/fs"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"jayarasa-backend/productphotos"
)

type ProductPhotoHandler struct {
	photos *productphotos.Store
}

func NewProductPhotoHandler(photos *productphotos.Store) *ProductPhotoHandler {
	return &ProductPhotoHandler{photos: photos}
}

func (h *ProductPhotoHandler) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, productphotos.MaxBytes+(64<<10))
	if err := c.Request.ParseMultipartForm(productphotos.MaxBytes); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Photo files must be 5 MB or smaller."})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Send a photo file in the multipart photo field."})
		}
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	if len(c.Request.MultipartForm.File) != 1 || len(c.Request.MultipartForm.File["photo"]) != 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Send one photo file in the multipart photo field."})
		return
	}
	file, _, err := c.Request.FormFile("photo")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Could not read the uploaded photo."})
		return
	}
	defer file.Close()
	path, err := h.photos.Save(file)
	switch {
	case err == nil:
		c.JSON(http.StatusCreated, gin.H{"data": gin.H{"image_url": path}})
	case errors.Is(err, productphotos.ErrTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Photo files must be 5 MB or smaller."})
	case errors.Is(err, productphotos.ErrImage):
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "Upload a valid JPEG or PNG image."})
	case errors.Is(err, productphotos.ErrDimensions):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "Photo width and height must be 4096 pixels or less."})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save the product photo."})
	}
}

func (h *ProductPhotoHandler) Get(c *gin.Context) {
	name := c.Param("name")
	file, err := h.photos.Open(productphotos.URLPrefix + name)
	if errors.Is(err, fs.ErrNotExist) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Product photo not found."})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load the product photo."})
		return
	}
	defer file.Close()
	c.Header("Content-Type", file.ContentType)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("ETag", strconv.Quote(name))
	http.ServeContent(c.Writer, c.Request, name, file.ModifiedAt, file)
}
