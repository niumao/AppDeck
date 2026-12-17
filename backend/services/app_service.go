package services

import (
	"context"
	"fmt"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/app"
	"appdeck/ent/category"
	"appdeck/ent/tenantappclick"
	"appdeck/models"
)

type AppService struct {
	versionService *VersionService
}

func NewAppService() *AppService {
	return &AppService{
		versionService: NewVersionService(),
	}
}

// AppCreateInput is the set of app fields settable on create.
type AppCreateInput struct {
	Name          string
	Description   string
	IconURL       string
	BigPicURL     string
	LaunchParam   string
	LaunchType    string
	RetroarchCore string
	RetroarchRom  string
	TitleID       string
	OrderNum      int
}

func appWithCategories(a *ent.App) models.AppWithCategories {
	categoryIDs := make([]string, len(a.Edges.Categories))
	for i, c := range a.Edges.Categories {
		categoryIDs[i] = c.ID
	}
	return models.AppWithCategories{App: a, CategoryIDs: categoryIDs}
}

func appsToAppWithCategories(apps []*ent.App) []models.AppWithCategories {
	result := make([]models.AppWithCategories, len(apps))
	for i, a := range apps {
		result[i] = appWithCategories(a)
	}
	return result
}

// GetAll 获取所有应用（带分类ID）
func (s *AppService) GetAll() ([]models.AppWithCategories, error) {
	apps, err := database.DB.App.Query().
		Where(app.DeletedAtIsNil()).
		Order(ent.Asc(app.FieldOrderNum)).
		WithCategories().
		All(context.Background())
	if err != nil {
		return nil, err
	}
	return appsToAppWithCategories(apps), nil
}

// GetByID 根据ID获取应用
func (s *AppService) GetByID(id string) (*models.AppWithCategories, error) {
	a, err := database.DB.App.Query().
		Where(app.ID(id)).
		WithCategories().
		Only(context.Background())
	if err != nil {
		return nil, err
	}
	result := appWithCategories(a)
	return &result, nil
}

func validateCategoriesExist(ctx context.Context, tx *ent.Tx, categoryIDs []string) error {
	count, err := tx.Category.Query().Where(category.IDIn(categoryIDs...)).Count(ctx)
	if err != nil {
		return err
	}
	if count != len(categoryIDs) {
		return fmt.Errorf("one or more categories not found")
	}
	return nil
}

// Create 创建应用
func (s *AppService) Create(input AppCreateInput, categoryIDs []string) (*models.AppWithCategories, error) {
	ctx := context.Background()
	created, err := ent.WithTxResult(ctx, database.DB, func(tx *ent.Tx) (*ent.App, error) {
		if len(categoryIDs) > 0 {
			if err := validateCategoriesExist(ctx, tx, categoryIDs); err != nil {
				return nil, err
			}
		}

		a, err := tx.App.Create().
			SetName(input.Name).
			SetDescription(input.Description).
			SetIconURL(input.IconURL).
			SetBigPicURL(input.BigPicURL).
			SetLaunchParam(input.LaunchParam).
			SetLaunchType(input.LaunchType).
			SetRetroarchCore(input.RetroarchCore).
			SetRetroarchRom(input.RetroarchRom).
			SetTitleID(input.TitleID).
			SetOrderNum(input.OrderNum).
			AddCategoryIDs(categoryIDs...).
			Save(ctx)
		if err != nil {
			return nil, err
		}

		if err := s.versionService.IncrementVersionTx(ctx, tx); err != nil {
			return nil, err
		}
		return a, nil
	})
	if err != nil {
		return nil, err
	}

	return s.GetByID(created.ID)
}

// Update 更新应用。updates keys are ent field names.
func (s *AppService) Update(id string, updates map[string]interface{}, categoryIDs []string) (*models.AppWithCategories, error) {
	ctx := context.Background()
	err := ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		if len(updates) > 0 {
			builder := tx.App.UpdateOneID(id)
			mut := builder.Mutation()
			for k, v := range updates {
				if err := mut.SetField(k, v); err != nil {
					return err
				}
			}
			if _, err := builder.Save(ctx); err != nil {
				return err
			}
		}

		if categoryIDs != nil {
			if len(categoryIDs) > 0 {
				if err := validateCategoriesExist(ctx, tx, categoryIDs); err != nil {
					return err
				}
			}
			if _, err := tx.App.UpdateOneID(id).
				ClearCategories().
				AddCategoryIDs(categoryIDs...).
				Save(ctx); err != nil {
				return err
			}
		}

		return s.versionService.IncrementVersionTx(ctx, tx)
	})
	if err != nil {
		return nil, err
	}

	return s.GetByID(id)
}

// Delete 删除应用
func (s *AppService) Delete(id string) error {
	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		err := tx.App.DeleteOneID(id).Exec(ctx)
		if err != nil {
			if ent.IsNotFound(err) {
				return fmt.Errorf("app not found")
			}
			return err
		}
		return s.versionService.IncrementVersionTx(ctx, tx)
	})
}

// BatchDelete soft-deletes multiple apps by their IDs
func (s *AppService) BatchDelete(ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("no app ids provided")
	}

	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		n, err := tx.App.Delete().Where(app.IDIn(ids...)).Exec(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("no apps found with provided ids")
		}
		return s.versionService.IncrementVersionTx(ctx, tx)
	})
}

// UpdateOrder 批量更新应用顺序
func (s *AppService) UpdateOrder(orders map[string]int) error {
	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		for id, order := range orders {
			if _, err := tx.App.UpdateOneID(id).SetOrderNum(order).Save(ctx); err != nil {
				return err
			}
		}
		return s.versionService.IncrementVersionTx(ctx, tx)
	})
}

// UpdateClickCount 更新点击统计
func (s *AppService) UpdateClickCount(appID string, count int) error {
	_, err := database.DB.App.UpdateOneID(appID).AddClickCount(count).Save(context.Background())
	return err
}

// UpdateTenantClickCount 更新租户维度的点击统计（upsert）。
func (s *AppService) UpdateTenantClickCount(tenantID, appID string, count int) error {
	return database.DB.TenantAppClick.Create().
		SetTenantID(tenantID).
		SetAppID(appID).
		SetClickCount(count).
		OnConflictColumns(tenantappclick.FieldTenantID, tenantappclick.FieldAppID).
		Update(func(u *ent.TenantAppClickUpsert) {
			u.AddClickCount(count)
		}).
		Exec(context.Background())
}

// FilterByCategory 根据分类筛选应用
func (s *AppService) FilterByCategory(categoryID string) ([]models.AppWithCategories, error) {
	apps, err := database.DB.App.Query().
		Where(app.DeletedAtIsNil(), app.HasCategoriesWith(category.ID(categoryID))).
		WithCategories().
		All(context.Background())
	if err != nil {
		return nil, err
	}
	return appsToAppWithCategories(apps), nil
}

// GetDeleted returns all soft-deleted apps
func (s *AppService) GetDeleted() ([]models.AppWithCategories, error) {
	apps, err := database.DB.App.Query().
		Where(app.DeletedAtNotNil()).
		WithCategories().
		Order(ent.Desc(app.FieldDeletedAt)).
		All(context.Background())
	if err != nil {
		return nil, err
	}
	return appsToAppWithCategories(apps), nil
}

// Recover restores a soft-deleted app
func (s *AppService) Recover(id string) error {
	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		n, err := tx.App.Update().
			Where(app.ID(id), app.DeletedAtNotNil()).
			ClearDeletedAt().
			Save(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("app not found or not deleted")
		}
		return s.versionService.IncrementVersionTx(ctx, tx)
	})
}

// GetAllRankings 一次性返回热门榜（order_num ASC）、飙升榜（全局 click_count DESC），
// 以及地区榜（tenantID 对应的 tenant_app_clicks.click_count DESC；tenantID 为空时返回 nil）。
func (s *AppService) GetAllRankings(tenantID string) (hot, trending, regional []models.AppWithCategories, err error) {
	ctx := context.Background()

	hotApps, err := database.DB.App.Query().
		Where(app.DeletedAtIsNil()).
		Order(ent.Asc(app.FieldOrderNum), ent.Asc(app.FieldID)).
		WithCategories().
		Limit(8).
		All(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	hot = appsToAppWithCategories(hotApps)

	trendingApps, err := database.DB.App.Query().
		Where(app.DeletedAtIsNil()).
		Order(ent.Desc(app.FieldClickCount), ent.Asc(app.FieldID)).
		WithCategories().
		Limit(8).
		All(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	trending = appsToAppWithCategories(trendingApps)

	if tenantID == "" {
		return hot, trending, nil, nil
	}

	clicks, err := database.DB.TenantAppClick.Query().
		Where(tenantappclick.TenantID(tenantID)).
		Order(ent.Desc(tenantappclick.FieldClickCount), ent.Asc(tenantappclick.FieldAppID)).
		Limit(8).
		All(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	appIDs := make([]string, len(clicks))
	for i, c := range clicks {
		appIDs[i] = c.AppID
	}
	if len(appIDs) == 0 {
		return hot, trending, nil, nil
	}

	regionalApps, err := database.DB.App.Query().
		Where(app.IDIn(appIDs...)).
		WithCategories().
		All(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	byID := make(map[string]*ent.App, len(regionalApps))
	for _, a := range regionalApps {
		byID[a.ID] = a
	}
	ordered := make([]*ent.App, 0, len(appIDs))
	for _, id := range appIDs {
		if a, ok := byID[id]; ok {
			ordered = append(ordered, a)
		}
	}
	regional = appsToAppWithCategories(ordered)

	return hot, trending, regional, nil
}
