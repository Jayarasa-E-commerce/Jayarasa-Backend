package services

import (
	"context"

	"jayarasa-backend/models"
	"jayarasa-backend/repositories"
)

type PackageSizeService struct {
	packageSizeRepo *repositories.PackageSizeRepository
}

func NewPackageSizeService(
	packageSizeRepo *repositories.PackageSizeRepository,
) *PackageSizeService {
	return &PackageSizeService{
		packageSizeRepo: packageSizeRepo,
	}
}

func (s *PackageSizeService) GetActivePackageSizes(
	ctx context.Context,
) ([]models.PackageSize, error) {
	return s.packageSizeRepo.GetActivePackageSizes(ctx)
}

func (s *PackageSizeService) GetPackageSizeByID(
	ctx context.Context,
	id string,
) (*models.PackageSize, error) {
	packageSize, err := s.packageSizeRepo.GetPackageSizeByID(ctx, id)
	if err != nil || packageSize == nil || !packageSize.IsActive {
		return nil, err
	}

	return packageSize, nil
}
