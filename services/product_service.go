package services

import (
	"context"

	"jayarasa-backend/models"
	"jayarasa-backend/repositories"
)

type ProductService struct {
	productRepo *repositories.ProductRepository
}

func NewProductService(
	productRepo *repositories.ProductRepository,
) *ProductService {
	return &ProductService{
		productRepo: productRepo,
	}
}

func (s *ProductService) GetActiveProducts(
	ctx context.Context,
	search string,
	categorySlug string,
	page int,
	limit int,
) ([]models.Product, int, error) {
	return s.productRepo.GetActiveProducts(
		ctx,
		search,
		categorySlug,
		page,
		limit,
	)
}

func (s *ProductService) GetProductByID(
	ctx context.Context,
	id string,
) (*models.Product, error) {
	return s.productRepo.GetProductByID(ctx, id)
}
