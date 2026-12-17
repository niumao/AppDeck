package services

import (
	"context"
	"errors"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/globalrechargepackage"
)

type GlobalPackageService struct{}

func NewGlobalPackageService() *GlobalPackageService {
	return &GlobalPackageService{}
}

// GetAll returns all global recharge packages with pagination
func (s *GlobalPackageService) GetAll(page, limit int) ([]*ent.GlobalRechargePackage, int64, error) {
	ctx := context.Background()
	query := database.DB.GlobalRechargePackage.Query().Where(globalrechargepackage.DeletedAtIsNil())

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	packages, err := query.
		Order(ent.Desc(globalrechargepackage.FieldStatus), ent.Asc(globalrechargepackage.FieldSortOrder), ent.Desc(globalrechargepackage.FieldCreatedAt)).
		Offset(offset).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, 0, err
	}

	return packages, int64(total), nil
}

// GetActivePackages returns all active packages for client display
func (s *GlobalPackageService) GetActivePackages() ([]*ent.GlobalRechargePackage, error) {
	return database.DB.GlobalRechargePackage.Query().
		Where(globalrechargepackage.DeletedAtIsNil(), globalrechargepackage.Status(1)).
		Order(ent.Asc(globalrechargepackage.FieldSortOrder)).
		All(context.Background())
}

// GetByID returns a single package by ID
func (s *GlobalPackageService) GetByID(id string) (*ent.GlobalRechargePackage, error) {
	return database.DB.GlobalRechargePackage.Get(context.Background(), id)
}

// Create creates a new global recharge package
func (s *GlobalPackageService) Create(name string, priceCents, realCents, bonusCents, sortOrder int) (string, error) {
	pkg, err := database.DB.GlobalRechargePackage.Create().
		SetName(name).
		SetPriceCents(priceCents).
		SetRealCents(realCents).
		SetBonusCents(bonusCents).
		SetSortOrder(sortOrder).
		SetStatus(1).
		Save(context.Background())
	if err != nil {
		return "", err
	}

	return pkg.ID, nil
}

// Update updates package fields. updates keys are ent field names.
func (s *GlobalPackageService) Update(id string, updates map[string]interface{}) error {
	builder := database.DB.GlobalRechargePackage.UpdateOneID(id)
	mut := builder.Mutation()
	for k, v := range updates {
		if err := mut.SetField(k, v); err != nil {
			return err
		}
	}
	_, err := builder.Save(context.Background())
	if ent.IsNotFound(err) {
		return errors.New("PACKAGE_NOT_FOUND")
	}
	return err
}

// UpdateStatus updates package status
func (s *GlobalPackageService) UpdateStatus(id string, status int) error {
	_, err := database.DB.GlobalRechargePackage.UpdateOneID(id).SetStatus(status).Save(context.Background())
	if ent.IsNotFound(err) {
		return errors.New("PACKAGE_NOT_FOUND")
	}
	return err
}

// Delete soft-deletes a global package
func (s *GlobalPackageService) Delete(id string) error {
	ctx := context.Background()
	pkg, err := database.DB.GlobalRechargePackage.Get(ctx, id)
	if err != nil {
		return errors.New("PACKAGE_NOT_FOUND")
	}
	_, err = pkg.Update().SetDeletedAt(time.Now()).Save(ctx)
	return err
}

// GetDeleted returns all soft-deleted global packages
func (s *GlobalPackageService) GetDeleted() ([]*ent.GlobalRechargePackage, error) {
	return database.DB.GlobalRechargePackage.Query().
		Where(globalrechargepackage.DeletedAtNotNil()).
		Order(ent.Desc(globalrechargepackage.FieldDeletedAt)).
		All(context.Background())
}

// Recover restores a soft-deleted global package
func (s *GlobalPackageService) Recover(id string) error {
	n, err := database.DB.GlobalRechargePackage.Update().
		Where(globalrechargepackage.ID(id), globalrechargepackage.DeletedAtNotNil()).
		ClearDeletedAt().
		Save(context.Background())
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("PACKAGE_NOT_FOUND")
	}
	return nil
}

// PermanentDelete permanently removes a soft-deleted global package from the database
func (s *GlobalPackageService) PermanentDelete(id string) error {
	n, err := database.DB.GlobalRechargePackage.Delete().
		Where(globalrechargepackage.ID(id), globalrechargepackage.DeletedAtNotNil()).
		Exec(context.Background())
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("PACKAGE_NOT_FOUND")
	}
	return nil
}
