package main

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"jayarasa-backend/config"
	"jayarasa-backend/middleware"
	"jayarasa-backend/productphotos"
)

func TestProductPhotoUploadRequiresSignIn(t *testing.T) {
	api, err := newRouter(nil, &config.Config{AppOrigin: testAppOrigin})
	if err != nil {
		t.Fatal(err)
	}
	browserRequest(t, api, "POST", "/api/admin/product-photos", testAppOrigin, "", nil, http.StatusUnauthorized)
}

func TestAdminUploadsPhotosAndStorefrontReadsThem(t *testing.T) {
	directory := t.TempDir()
	api, err := newRouter(nil, &config.Config{AppOrigin: testAppOrigin, ProductPhotoDir: directory})
	if err != nil {
		t.Fatal(err)
	}
	adminAPI := gin.New()
	registerProtectedRoutes(adminAPI.Group("/api"), middleware.RequireUser(storefrontTestSessions{
		"admin-session":  {ID: adminID, Role: "ADMIN"},
		"worker-session": {ID: workerID, Role: "WORKER"},
	}, testAppOrigin), nil, productphotos.NewStore(directory))
	admin := &http.Cookie{Name: middleware.SessionCookieName, Value: "admin-session"}
	worker := &http.Cookie{Name: middleware.SessionCookieName, Value: "worker-session"}
	pngBytes := testPNG(t, 2)
	assertUpload := func(content []byte, cookie *http.Cookie, origin string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := newPhotoUpload(t, content)
		req.Header.Set("Origin", origin)
		req.AddCookie(cookie)
		res := httptest.NewRecorder()
		adminAPI.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("upload got HTTP %d, want %d: %s", res.Code, status, res.Body)
		}
		return res
	}
	assertUpload(pngBytes, worker, testAppOrigin, http.StatusForbidden)
	assertUpload(pngBytes, admin, "https://other.example.test", http.StatusForbidden)
	assertUpload([]byte("<html>not a photo</html>"), admin, testAppOrigin, http.StatusUnsupportedMediaType)
	assertUpload(make([]byte, productphotos.MaxBytes+1), admin, testAppOrigin, http.StatusRequestEntityTooLarge)
	assertUpload(testPNG(t, productphotos.MaxDimension+1), admin, testAppOrigin, http.StatusUnprocessableEntity)
	result := assertUpload(pngBytes, admin, testAppOrigin, http.StatusCreated)
	path, _ := responseData(t, result)["image_url"].(string)
	if !strings.HasPrefix(path, "/api/product-photos/") || !strings.HasSuffix(path, ".png") {
		t.Fatalf("expected a same-origin PNG path, got %q", path)
	}
	photo := browserRequest(t, api, "GET", path, "", "", nil, http.StatusOK)
	if !bytes.Equal(photo.Body.Bytes(), pngBytes) || photo.Header().Get("Content-Type") != "image/png" || photo.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("the public path should serve the uploaded image with its verified media type")
	}
	if tag := photo.Header().Get("ETag"); tag != "" {
		browserRequest(t, api, "GET", path, "", "", nil, http.StatusNotModified, http.Header{"If-None-Match": {tag}})
	} else {
		t.Fatal("the immutable photo should include a cache validator")
	}
	browserRequest(t, api, "GET", "/api/product-photos/"+strings.Repeat("f", 64)+".png", "", "", nil, http.StatusNotFound)
	browserRequest(t, api, "GET", "/api/product-photos/local-config.txt", "", "", nil, http.StatusNotFound)
	var jpegBytes bytes.Buffer
	if err := jpeg.Encode(&jpegBytes, image.NewRGBA(image.Rect(0, 0, 2, 1)), nil); err != nil {
		t.Fatal(err)
	}
	jpegResult := assertUpload(jpegBytes.Bytes(), admin, testAppOrigin, http.StatusCreated)
	jpegPath, _ := responseData(t, jpegResult)["image_url"].(string)
	jpegPhoto := browserRequest(t, api, "GET", jpegPath, "", "", nil, http.StatusOK)
	if !strings.HasSuffix(jpegPath, ".jpg") || jpegPhoto.Header().Get("Content-Type") != "image/jpeg" || !bytes.Equal(jpegPhoto.Body.Bytes(), jpegBytes.Bytes()) {
		t.Fatal("the stored file type must follow the photo contents rather than its upload filename")
	}

	// Catalog writes cannot link a photo that Go will not serve.
	for _, imageURL := range []string{"https://old.example.test/photo.png", "/api/product-photos/" + strings.Repeat("f", 64) + ".png"} {
		body := fmt.Sprintf(`{"category_id":%q,"name":"Cashews","slug":"cashews","image_url":%q}`, variantID, imageURL)
		browserRequest(t, adminAPI, "POST", "/api/admin/products", testAppOrigin, body, admin, http.StatusBadRequest)
	}
}

func testPNG(t *testing.T, width int) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, width, 1))); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func newPhotoUpload(t *testing.T, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("photo", "product.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/admin/product-photos", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	return req
}
