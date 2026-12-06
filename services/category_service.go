package services

import (
	"context"

	"jayarasa-backend/models"
	"jayarasa-backend/repositories"
)

type CategoryService struct {
	categoryRepo *repositories.CategoryRepository
}

func NewCategoryService(
	categoryRepo *repositories.CategoryRepository,
) *CategoryService {
	return &CategoryService{
		categoryRepo: categoryRepo,
	}
}

func (s *CategoryService) GetActiveCategories(
	ctx context.Context,
) ([]models.Category, error) {
	return s.categoryRepo.GetActiveCategories(ctx)
}

func (s *CategoryService) GetCategoryByID(
	ctx context.Context,
	id string,
) (*models.Category, error) {
	return s.categoryRepo.GetCategoryByID(ctx, id)
}
