package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testFulfillment(t *testing.T, api http.Handler, id string) {
	t.Helper()
	const queue = "/api/worker/orders"
	path := queue + "/" + id
	request(t, api, "GET", queue, "", "", 401)
	request(t, api, "GET", queue, "customer", "", 403)
	request(t, api, "GET", queue+"?status=BAD", "worker", "", 400)
	request(t, api, "GET", queue+"?limit=101", "worker", "", 400)
	orders := responseList(t, request(t, api, "GET", queue+"?status=PENDING&limit=1", "worker", "", 200))
	if len(orders) != 1 || orders[0]["id"] != id {
		t.Fatalf("unexpected worker queue: %v", orders)
	}
	detail := responseData(t, request(t, api, "GET", path, "worker", "", 200))
	if len(detail["items"].([]any)) != 1 || detail["status"] != "PENDING" {
		t.Fatalf("unexpected packing details: %v", detail)
	}
	request(t, api, "PATCH", path+"/status", "customer", `{"status":"PROCESSING"}`, 403)
	request(t, api, "PATCH", path+"/status", "worker", `{"status":"CANCELLED"}`, 400)
	request(t, api, "PATCH", path+"/status", "worker", `{"status":"DISPATCHED"}`, 409)
	for _, status := range []string{"PROCESSING", "PROCESSING", "READY_FOR_DISPATCH", "DISPATCHED", "COMPLETED"} {
		body := fmt.Sprintf(`{"status":%q}`, status)
		updated := responseData(t, request(t, api, "PATCH", path+"/status", "worker", body, 200))
		if updated["status"] != status {
			t.Fatalf("order did not advance to %s: %v", status, updated)
		}
	}
	request(t, api, "POST", "/api/admin/orders/"+id+"/cancel", "admin", "", 409)
	order := responseData(t, request(t, api, "GET", "/api/orders/"+id, "customer", "", 200))
	if order["status"] != "COMPLETED" {
		t.Fatalf("customer cannot see the completed order: %v", order)
	}
}

func testAdminCatalog(t *testing.T, api http.Handler) {
	t.Helper()
	const admin = "/api/admin"
	const categoryBody = `{"name":"Fruit","slug":"fruit"}`
	request(t, api, "POST", admin+"/categories", "worker", categoryBody, 403)
	request(t, api, "POST", admin+"/categories", "customer", categoryBody, 403)
	request(t, api, "POST", admin+"/categories", "admin", `{"name":"   ","slug":"fruit"}`, 400)
	category := responseData(t, request(t, api, "POST", admin+"/categories", "admin", categoryBody, 201))
	request(t, api, "POST", admin+"/categories", "admin", categoryBody, 409)
	request(t, api, "PUT", admin+"/categories/"+category["id"].(string), "admin", categoryBody, 400)
	size := responseData(t, request(t, api, "POST", admin+"/package-sizes", "admin", `{"name":"200g","weight_grams":200}`, 201))
	request(t, api, "GET", "/api/package-sizes/"+size["id"].(string), "", "", 200)
	upload := newPhotoUpload(t, testPNG(t, 2))
	upload.Header.Set("Authorization", "Bearer admin")
	photo := httptest.NewRecorder()
	api.ServeHTTP(photo, upload)
	if photo.Code != http.StatusCreated {
		t.Fatalf("could not upload product photo: %d %s", photo.Code, photo.Body)
	}
	photoURL := responseData(t, photo)["image_url"].(string)
	productBody := fmt.Sprintf(`{"category_id":%q,"name":"Mango","slug":"mango","image_url":%q}`, category["id"], photoURL)
	product := responseData(t, request(t, api, "POST", admin+"/products", "admin", productBody, 201))
	productPath := "/products/" + product["id"].(string)
	request(t, api, "GET", "/api"+productPath, "", "", 404)
	badVariant := fmt.Sprintf(`{"product_id":%q,"package_size_id":%q,"price":"12.345"}`, product["id"], size["id"])
	request(t, api, "POST", admin+"/product-variants", "admin", badVariant, 400)
	variantBody := fmt.Sprintf(`{"product_id":%q,"package_size_id":%q,"price":"200.50"}`, product["id"], size["id"])
	variant := responseData(t, request(t, api, "POST", admin+"/product-variants", "admin", variantBody, 201))
	if variant["stock_quantity"] != float64(0) || variant["price"] != "200.50" || variant["package_size_name"] != "200g" {
		t.Fatalf("unexpected variant: %v", variant)
	}
	request(t, api, "POST", admin+"/product-variants", "admin", variantBody, 409)
	publicProduct := responseData(t, request(t, api, "GET", "/api"+productPath, "", "", 200))
	if publicProduct["image_url"] != photoURL {
		t.Fatalf("public product did not return its managed photo: %v", publicProduct)
	}
	metadata := fmt.Sprintf(`{"category_id":%q,"name":"Mango","slug":"mango","is_active":true}`, category["id"])
	metadataUpdate := responseData(t, request(t, api, "PUT", admin+productPath, "admin", metadata, 200))
	if metadataUpdate["image_url"] != photoURL {
		t.Fatal("saving product details without a photo field must retain the current photo")
	}
	removePhoto := fmt.Sprintf(`{"category_id":%q,"name":"Mango","slug":"mango","is_active":true,"image_url":null}`, category["id"])
	removed := responseData(t, request(t, api, "PUT", admin+productPath, "admin", removePhoto, 200))
	if removed["image_url"] != nil {
		t.Fatal("an explicit null must remove the photo from the product")
	}
	supplier := responseData(t, request(t, api, "POST", admin+"/suppliers", "admin", `{"name":"Orchard","email":"orders@example.com"}`, 201))
	request(t, api, "GET", admin+"/suppliers/"+supplier["id"].(string), "admin", "", 200)
	request(t, api, "GET", admin+"/suppliers", "admin", "", 200)

	const stockPath = admin + "/inventory-adjustments"
	const stockKey = "60000000-0000-4000-8000-000000000010"
	const failedKey = "60000000-0000-4000-8000-000000000011"
	restock := fmt.Sprintf(`{"product_variant_id":%q,"quantity":5,"adjustment_type":"RESTOCK","reason":"New delivery"}`, variant["id"])
	request(t, api, "POST", stockPath, "admin", restock, 400)
	adjustment := responseData(t, request(t, api, "POST", stockPath, "admin", restock, 201, stockKey))
	if adjustment["created_by"] != adminID {
		t.Fatalf("inventory adjustment is missing its actor: %v", adjustment)
	}
	replay := responseData(t, request(t, api, "POST", stockPath, "admin", restock, 200, stockKey))
	if replay["id"] != adjustment["id"] {
		t.Fatalf("adjustment retry returned a new entry: %v", replay)
	}
	damaged := fmt.Sprintf(`{"product_variant_id":%q,"quantity":-6,"adjustment_type":"DAMAGED"}`, variant["id"])
	request(t, api, "POST", stockPath, "admin", damaged, 409, stockKey)
	request(t, api, "POST", stockPath, "admin", damaged, 409, failedKey)
	variantPath := admin + "/product-variants/" + variant["id"].(string)
	archived := fmt.Sprintf(`{"product_id":%q,"package_size_id":%q,"price":"220.00","is_active":false}`, product["id"], size["id"])
	updated := responseData(t, request(t, api, "PUT", variantPath, "admin", archived, 200))
	if updated["stock_quantity"] != float64(5) || updated["is_active"] != false {
		t.Fatalf("update did not preserve stock or hide the variant: %v", updated)
	}
	entries := responseList(t, request(t, api, "GET", stockPath+"?product_variant_id="+variant["id"].(string), "admin", "", 200))
	if len(entries) != 1 {
		t.Fatalf("invalid or replayed stock updates were recorded: %v", entries)
	}
	request(t, api, "GET", "/api"+productPath, "", "", 404)
	adminProduct := responseData(t, request(t, api, "GET", admin+productPath, "admin", "", 200))
	variants := adminProduct["variants"].([]any)
	if len(variants) != 1 || variants[0].(map[string]any)["is_active"] != false {
		t.Fatalf("admin catalog is missing the archived variant: %v", variants)
	}
}

func testCancellation(t *testing.T, db *pgxpool.Pool, api http.Handler) {
	t.Helper()
	const key = "60000000-0000-4000-8000-000000000020"
	const delivery = `{"customer_name":"Test Customer","phone":"077 123 4567","delivery_address":"10 Test Street, Colombo"}`
	var originalStock int
	if err := db.QueryRow(t.Context(), `SELECT stock_quantity FROM product_variants WHERE id = $1`, variantID).Scan(&originalStock); err != nil {
		t.Fatal(err)
	}
	request(t, api, "POST", "/api/cart/items", "customer", fmt.Sprintf(`{"product_variant_id":%q,"quantity":1}`, variantID), 200)
	order := responseData(t, request(t, api, "POST", "/api/orders", "customer", delivery, 201, key))
	id := order["id"].(string)
	path := "/api/admin/orders/" + id + "/cancel"
	request(t, api, "POST", path, "worker", "", 403)
	request(t, api, "POST", path, "customer", "", 403)
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			<-start
			responses <- performRequest(api, "POST", path, "admin", "")
		}()
	}
	close(start)
	for range 2 {
		response := <-responses
		if response.Code != 200 || responseData(t, response)["status"] != "CANCELLED" {
			t.Fatalf("cancel did not return the cancelled order: %d %s", response.Code, response.Body)
		}
	}
	var stock, adjustments int
	if err := db.QueryRow(t.Context(), `
		SELECT stock_quantity, (SELECT COUNT(*) FROM inventory_adjustments WHERE product_variant_id = $1 AND reason = $2)
		FROM product_variants WHERE id = $1`, variantID, "Order cancelled: "+order["order_number"].(string)).Scan(&stock, &adjustments); err != nil {
		t.Fatal(err)
	}
	if stock != originalStock || adjustments != 1 {
		t.Fatalf("stock = %d, want %d; cancellation adjustments = %d, want 1", stock, originalStock, adjustments)
	}
	request(t, api, "PATCH", "/api/worker/orders/"+id+"/status", "worker", `{"status":"PROCESSING"}`, 409)
	visible := responseData(t, request(t, api, "GET", "/api/orders/"+id, "customer", "", 200))
	if visible["status"] != "CANCELLED" {
		t.Fatalf("customer cannot see the cancellation: %v", visible)
	}
}

func responseList(t *testing.T, w *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	var envelope struct{ Data []map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || envelope.Data == nil {
		t.Fatalf("expected a data array, got %s: %v", w.Body, err)
	}
	return envelope.Data
}
