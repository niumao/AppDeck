package services

import (
	"context"
	"fmt"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/app"
	"appdeck/ent/category"
	"appdeck/models"
)

type CategoryService struct {
	versionService *VersionService
}

func NewCategoryService() *CategoryService {
	return &CategoryService{
		versionService: NewVersionService(),
	}
}

// GetAll 获取所有分类
func (s *CategoryService) GetAll() ([]*ent.Category, error) {
	return database.DB.Category.Query().
		Order(ent.Asc(category.FieldOrderNum)).
		All(context.Background())
}

// GetAllWithAppCount 获取所有分类（带应用数量）
func (s *CategoryService) GetAllWithAppCount() ([]models.CategoryWithAppCount, error) {
	ctx := context.Background()
	categories, err := database.DB.Category.Query().
		Order(ent.Asc(category.FieldOrderNum)).
		WithApps().
		All(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]models.CategoryWithAppCount, len(categories))
	for i, cat := range categories {
		result[i] = models.CategoryWithAppCount{
			Category: cat,
			AppCount: len(cat.Edges.Apps),
		}
	}
	return result, nil
}

// GetByID 根据ID获取分类
func (s *CategoryService) GetByID(id string) (*ent.Category, error) {
	return database.DB.Category.Get(context.Background(), id)
}

// Create 创建分类
func (s *CategoryService) Create(name string, orderNum int) (*ent.Category, error) {
	ctx := context.Background()
	return ent.WithTxResult(ctx, database.DB, func(tx *ent.Tx) (*ent.Category, error) {
		cat, err := tx.Category.Create().SetName(name).SetOrderNum(orderNum).Save(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.versionService.IncrementVersionTx(ctx, tx); err != nil {
			return nil, err
		}
		return cat, nil
	})
}

// Update 更新分类。updates keys are ent field names.
func (s *CategoryService) Update(id string, updates map[string]interface{}) (*ent.Category, error) {
	ctx := context.Background()
	err := ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		builder := tx.Category.UpdateOneID(id)
		mut := builder.Mutation()
		for k, v := range updates {
			if err := mut.SetField(k, v); err != nil {
				return err
			}
		}
		if _, err := builder.Save(ctx); err != nil {
			return err
		}
		return s.versionService.IncrementVersionTx(ctx, tx)
	})
	if err != nil {
		return nil, err
	}
	return s.GetByID(id)
}

// Delete 删除分类
func (s *CategoryService) Delete(id string) error {
	ctx := context.Background()

	count, err := database.DB.App.Query().Where(app.HasCategoriesWith(category.ID(id))).Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("该分类下还有 %d 个应用，无法删除", count)
	}

	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		if err := tx.Category.DeleteOneID(id).Exec(ctx); err != nil {
			return err
		}
		return s.versionService.IncrementVersionTx(ctx, tx)
	})
}

// UpdateOrder 批量更新分类顺序
func (s *CategoryService) UpdateOrder(orders map[string]int) error {
	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		for id, order := range orders {
			if _, err := tx.Category.UpdateOneID(id).SetOrderNum(order).Save(ctx); err != nil {
				return err
			}
		}
		return s.versionService.IncrementVersionTx(ctx, tx)
	})
}
