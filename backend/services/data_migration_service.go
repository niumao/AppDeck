package services

import (
	"context"
	"fmt"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/app"
	"appdeck/ent/billingplan"
	"appdeck/ent/category"
	"appdeck/ent/globalrechargepackage"
	"appdeck/ent/moonlighthost"
	"appdeck/ent/planset"
	"appdeck/ent/setting"
	"appdeck/ent/systemconfig"
)

var ValidExportTables = []string{
	"apps", "categories", "plan_sets", "billing_plans",
	"global_packages", "system_config", "settings",
	"moonlight_hosts", "versions",
}

type ExportMetadata struct {
	Version    int       `json:"version"`
	ExportedAt time.Time `json:"exported_at"`
	Source     string    `json:"source"`
	Tables     []string  `json:"tables"`
}

type ExportData struct {
	Metadata       ExportMetadata               `json:"metadata"`
	Apps           []*ent.App                   `json:"apps,omitempty"`
	Categories     []*ent.Category              `json:"categories,omitempty"`
	AppCategories  []AppCategoryLink            `json:"app_categories,omitempty"`
	PlanSets       []*ent.PlanSet               `json:"plan_sets,omitempty"`
	BillingPlans   []*ent.BillingPlan           `json:"billing_plans,omitempty"`
	GlobalPackages []*ent.GlobalRechargePackage `json:"global_packages,omitempty"`
	SystemConfig   []*ent.SystemConfig          `json:"system_config,omitempty"`
	Settings       []*ent.Setting               `json:"settings,omitempty"`
	MoonlightHosts []MoonlightHostExport        `json:"moonlight_hosts,omitempty"`
	Versions       []*ent.Version               `json:"versions,omitempty"`
}

type AppCategoryLink struct {
	AppID      string `json:"app_id"`
	CategoryID string `json:"category_id"`
}

type MoonlightHostExport struct {
	ID      string `json:"id"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	Enabled bool   `json:"enabled"`
}

type TableResult struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
}

type DataMigrationService struct {
	db *ent.Client
}

func NewDataMigrationService() *DataMigrationService {
	return &DataMigrationService{db: database.DB}
}

func (s *DataMigrationService) ValidateTableKeys(tables []string) error {
	valid := make(map[string]bool)
	for _, t := range ValidExportTables {
		valid[t] = true
	}
	for _, t := range tables {
		if !valid[t] {
			return fmt.Errorf("invalid table key: %s", t)
		}
	}
	return nil
}

func (s *DataMigrationService) Export(tables []string) (*ExportData, error) {
	ctx := context.Background()
	tableSet := make(map[string]bool)
	for _, t := range tables {
		tableSet[t] = true
	}

	data := &ExportData{
		Metadata: ExportMetadata{
			Version:    1,
			ExportedAt: time.Now().UTC(),
			Source:     "appdeck",
			Tables:     tables,
		},
	}

	if tableSet["categories"] {
		categories, err := s.db.Category.Query().Order(ent.Asc(category.FieldOrderNum)).All(ctx)
		if err != nil {
			return nil, fmt.Errorf("export categories: %w", err)
		}
		data.Categories = categories
	}

	if tableSet["apps"] {
		apps, err := s.db.App.Query().
			Where(app.DeletedAtIsNil()).
			Order(ent.Asc(app.FieldOrderNum)).
			WithCategories().
			All(ctx)
		if err != nil {
			return nil, fmt.Errorf("export apps: %w", err)
		}
		data.Apps = apps

		var links []AppCategoryLink
		for _, a := range apps {
			for _, c := range a.Edges.Categories {
				links = append(links, AppCategoryLink{AppID: a.ID, CategoryID: c.ID})
			}
		}
		data.AppCategories = links

		hasAppCats := false
		for _, t := range data.Metadata.Tables {
			if t == "app_categories" {
				hasAppCats = true
				break
			}
		}
		if !hasAppCats {
			data.Metadata.Tables = append(data.Metadata.Tables, "app_categories")
		}
	}

	if tableSet["plan_sets"] {
		planSets, err := s.db.PlanSet.Query().All(ctx)
		if err != nil {
			return nil, fmt.Errorf("export plan_sets: %w", err)
		}
		data.PlanSets = planSets
	}

	if tableSet["billing_plans"] {
		plans, err := s.db.BillingPlan.Query().All(ctx)
		if err != nil {
			return nil, fmt.Errorf("export billing_plans: %w", err)
		}
		data.BillingPlans = plans
	}

	if tableSet["global_packages"] {
		pkgs, err := s.db.GlobalRechargePackage.Query().All(ctx)
		if err != nil {
			return nil, fmt.Errorf("export global_packages: %w", err)
		}
		data.GlobalPackages = pkgs
	}

	if tableSet["system_config"] {
		configs, err := s.db.SystemConfig.Query().All(ctx)
		if err != nil {
			return nil, fmt.Errorf("export system_config: %w", err)
		}
		data.SystemConfig = configs
	}

	if tableSet["settings"] {
		settings, err := s.db.Setting.Query().All(ctx)
		if err != nil {
			return nil, fmt.Errorf("export settings: %w", err)
		}
		data.Settings = settings
	}

	if tableSet["moonlight_hosts"] {
		hosts, err := s.db.MoonlightHost.Query().All(ctx)
		if err != nil {
			return nil, fmt.Errorf("export moonlight_hosts: %w", err)
		}
		exports := make([]MoonlightHostExport, len(hosts))
		for i, h := range hosts {
			exports[i] = MoonlightHostExport{
				ID:      h.ID,
				Host:    h.Host,
				Port:    h.Port,
				Enabled: h.Enabled,
			}
		}
		data.MoonlightHosts = exports
	}

	if tableSet["versions"] {
		versions, err := s.db.Version.Query().All(ctx)
		if err != nil {
			return nil, fmt.Errorf("export versions: %w", err)
		}
		data.Versions = versions
	}

	return data, nil
}

func (s *DataMigrationService) Import(data *ExportData) (map[string]*TableResult, error) {
	if data.Metadata.Version != 1 {
		return nil, fmt.Errorf("unsupported export format version: %d", data.Metadata.Version)
	}

	ctx := context.Background()
	results := make(map[string]*TableResult)

	err := ent.WithTx(ctx, s.db, func(tx *ent.Tx) error {
		if len(data.Categories) > 0 {
			r := &TableResult{}
			for _, item := range data.Categories {
				if err := upsertCategory(ctx, tx, item, r); err != nil {
					return fmt.Errorf("import categories: %w", err)
				}
			}
			results["categories"] = r
		}

		if len(data.SystemConfig) > 0 {
			r := &TableResult{}
			for _, item := range data.SystemConfig {
				if err := upsertSystemConfig(ctx, tx, item, r); err != nil {
					return fmt.Errorf("import system_config: %w", err)
				}
			}
			results["system_config"] = r
		}

		if len(data.Settings) > 0 {
			r := &TableResult{}
			for _, item := range data.Settings {
				if err := upsertSetting(ctx, tx, item, r); err != nil {
					return fmt.Errorf("import settings: %w", err)
				}
			}
			results["settings"] = r
		}

		if len(data.Versions) > 0 {
			r := &TableResult{}
			for _, item := range data.Versions {
				if err := upsertVersion(ctx, tx, item, r); err != nil {
					return fmt.Errorf("import versions: %w", err)
				}
			}
			results["versions"] = r
		}

		if len(data.PlanSets) > 0 {
			r := &TableResult{}
			for _, item := range data.PlanSets {
				if err := upsertPlanSet(ctx, tx, item, r); err != nil {
					return fmt.Errorf("import plan_sets: %w", err)
				}
			}
			results["plan_sets"] = r
		}

		if len(data.BillingPlans) > 0 {
			r := &TableResult{}
			for _, item := range data.BillingPlans {
				if err := upsertBillingPlan(ctx, tx, item, r); err != nil {
					return fmt.Errorf("import billing_plans: %w", err)
				}
			}
			results["billing_plans"] = r
		}

		if len(data.GlobalPackages) > 0 {
			r := &TableResult{}
			for _, item := range data.GlobalPackages {
				if err := upsertGlobalPackage(ctx, tx, item, r); err != nil {
					return fmt.Errorf("import global_packages: %w", err)
				}
			}
			results["global_packages"] = r
		}

		if len(data.Apps) > 0 {
			r := &TableResult{}
			for _, item := range data.Apps {
				if err := upsertApp(ctx, tx, item, r); err != nil {
					return fmt.Errorf("import apps: %w", err)
				}
			}
			results["apps"] = r
		}

		if len(data.AppCategories) > 0 {
			byApp := make(map[string][]string)
			for _, link := range data.AppCategories {
				byApp[link.AppID] = append(byApp[link.AppID], link.CategoryID)
			}
			for _, a := range data.Apps {
				if _, err := tx.App.UpdateOneID(a.ID).
					ClearCategories().
					AddCategoryIDs(byApp[a.ID]...).
					Save(ctx); err != nil {
					return fmt.Errorf("import app_categories: %w", err)
				}
			}
			results["app_categories"] = &TableResult{Created: len(data.AppCategories)}
		}

		if len(data.MoonlightHosts) > 0 {
			r := &TableResult{}
			for _, h := range data.MoonlightHosts {
				exists, err := tx.MoonlightHost.Query().Where(moonlighthost.ID(h.ID)).Exist(ctx)
				if err != nil {
					return fmt.Errorf("check moonlight_host: %w", err)
				}
				if exists {
					if _, err := tx.MoonlightHost.UpdateOneID(h.ID).
						SetHost(h.Host).
						SetPort(h.Port).
						SetEnabled(h.Enabled).
						Save(ctx); err != nil {
						return fmt.Errorf("update moonlight_host: %w", err)
					}
					r.Updated++
				} else {
					if _, err := tx.MoonlightHost.Create().
						SetID(h.ID).
						SetHost(h.Host).
						SetPort(h.Port).
						SetEnabled(h.Enabled).
						Save(ctx); err != nil {
						return fmt.Errorf("create moonlight_host: %w", err)
					}
					r.Created++
				}
			}
			results["moonlight_hosts"] = r
		}

		return nil
	})

	if err != nil {
		return nil, err
	}
	return results, nil
}

// Each upsertX below does an explicit existence check before writing, so
// created-vs-updated is determined directly rather than inferred from
// RowsAffected -- the old GORM version relied on MySQL's
// INSERT...ON DUPLICATE KEY UPDATE returning 1 for insert / 2 for update,
// which Postgres's ON CONFLICT DO UPDATE doesn't replicate (it always
// reports 1 either way).

func upsertCategory(ctx context.Context, tx *ent.Tx, item *ent.Category, r *TableResult) error {
	exists, err := tx.Category.Query().Where(category.ID(item.ID)).Exist(ctx)
	if err != nil {
		return err
	}
	if exists {
		_, err = tx.Category.UpdateOneID(item.ID).SetName(item.Name).SetOrderNum(item.OrderNum).Save(ctx)
		r.Updated++
	} else {
		_, err = tx.Category.Create().SetID(item.ID).SetName(item.Name).SetOrderNum(item.OrderNum).Save(ctx)
		r.Created++
	}
	return err
}

// SystemConfig has a DB-assigned int id (no custom id field), so it can't be
// recreated with a specific ID on import -- match by its natural key instead.
func upsertSystemConfig(ctx context.Context, tx *ent.Tx, item *ent.SystemConfig, r *TableResult) error {
	existing, err := tx.SystemConfig.Query().Where(systemconfig.Key(item.Key)).Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}
	if existing != nil {
		_, err = existing.Update().SetValue(item.Value).SetDescription(item.Description).Save(ctx)
		r.Updated++
	} else {
		_, err = tx.SystemConfig.Create().
			SetKey(item.Key).SetValue(item.Value).SetDescription(item.Description).
			Save(ctx)
		r.Created++
	}
	return err
}

func upsertSetting(ctx context.Context, tx *ent.Tx, item *ent.Setting, r *TableResult) error {
	exists, err := tx.Setting.Query().Where(setting.ID(item.ID)).Exist(ctx)
	if err != nil {
		return err
	}
	if exists {
		_, err = tx.Setting.UpdateOneID(item.ID).SetKey(item.Key).SetValue(item.Value).Save(ctx)
		r.Updated++
	} else {
		_, err = tx.Setting.Create().SetID(item.ID).SetKey(item.Key).SetValue(item.Value).Save(ctx)
		r.Created++
	}
	return err
}

// Version is a singleton row with a DB-assigned int id -- there's only ever
// one, identified by existing or not, not by matching its (unsettable) ID.
func upsertVersion(ctx context.Context, tx *ent.Tx, item *ent.Version, r *TableResult) error {
	existing, err := tx.Version.Query().First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}
	if existing == nil {
		_, err = tx.Version.Create().SetVersion(item.Version).Save(ctx)
		r.Created++
		return err
	}
	_, err = existing.Update().SetVersion(item.Version).Save(ctx)
	r.Updated++
	return err
}

func upsertPlanSet(ctx context.Context, tx *ent.Tx, item *ent.PlanSet, r *TableResult) error {
	exists, err := tx.PlanSet.Query().Where(planset.ID(item.ID)).Exist(ctx)
	if err != nil {
		return err
	}
	if exists {
		b := tx.PlanSet.UpdateOneID(item.ID).
			SetName(item.Name).SetDescription(item.Description).
			SetIsDefault(item.IsDefault).SetStatus(item.Status)
		if item.StandardPlanID != nil {
			b = b.SetStandardPlanID(*item.StandardPlanID)
		}
		if item.GlobalRatePlanID != nil {
			b = b.SetGlobalRatePlanID(*item.GlobalRatePlanID)
		}
		if _, err := b.Save(ctx); err != nil {
			return err
		}
		r.Updated++
		return nil
	}

	b := tx.PlanSet.Create().SetID(item.ID).
		SetName(item.Name).SetDescription(item.Description).
		SetIsDefault(item.IsDefault).SetStatus(item.Status)
	if item.StandardPlanID != nil {
		b = b.SetStandardPlanID(*item.StandardPlanID)
	}
	if item.GlobalRatePlanID != nil {
		b = b.SetGlobalRatePlanID(*item.GlobalRatePlanID)
	}
	if _, err := b.Save(ctx); err != nil {
		return err
	}
	r.Created++
	return nil
}

func upsertBillingPlan(ctx context.Context, tx *ent.Tx, item *ent.BillingPlan, r *TableResult) error {
	exists, err := tx.BillingPlan.Query().Where(billingplan.ID(item.ID)).Exist(ctx)
	if err != nil {
		return err
	}
	if exists {
		b := tx.BillingPlan.UpdateOneID(item.ID).
			SetName(item.Name).SetRate(item.Rate).SetUnit(item.Unit).
			SetType(item.Type).SetPriceCents(item.PriceCents).SetGivesMinutes(item.GivesMinutes).
			SetDescription(item.Description).SetIsDefault(item.IsDefault).SetStatus(item.Status)
		if item.PlanSetID != nil {
			b = b.SetPlanSetID(*item.PlanSetID)
		}
		_, err = b.Save(ctx)
		r.Updated++
	} else {
		b := tx.BillingPlan.Create().SetID(item.ID).
			SetName(item.Name).SetRate(item.Rate).SetUnit(item.Unit).
			SetType(item.Type).SetPriceCents(item.PriceCents).SetGivesMinutes(item.GivesMinutes).
			SetDescription(item.Description).SetIsDefault(item.IsDefault).SetStatus(item.Status)
		if item.PlanSetID != nil {
			b = b.SetPlanSetID(*item.PlanSetID)
		}
		_, err = b.Save(ctx)
		r.Created++
	}
	return err
}

func upsertGlobalPackage(ctx context.Context, tx *ent.Tx, item *ent.GlobalRechargePackage, r *TableResult) error {
	exists, err := tx.GlobalRechargePackage.Query().Where(globalrechargepackage.ID(item.ID)).Exist(ctx)
	if err != nil {
		return err
	}
	if exists {
		_, err = tx.GlobalRechargePackage.UpdateOneID(item.ID).
			SetName(item.Name).SetPriceCents(item.PriceCents).SetRealCents(item.RealCents).
			SetBonusCents(item.BonusCents).SetSortOrder(item.SortOrder).SetStatus(item.Status).
			Save(ctx)
		r.Updated++
	} else {
		_, err = tx.GlobalRechargePackage.Create().SetID(item.ID).
			SetName(item.Name).SetPriceCents(item.PriceCents).SetRealCents(item.RealCents).
			SetBonusCents(item.BonusCents).SetSortOrder(item.SortOrder).SetStatus(item.Status).
			Save(ctx)
		r.Created++
	}
	return err
}

func upsertApp(ctx context.Context, tx *ent.Tx, item *ent.App, r *TableResult) error {
	exists, err := tx.App.Query().Where(app.ID(item.ID)).Exist(ctx)
	if err != nil {
		return err
	}
	if exists {
		_, err = tx.App.UpdateOneID(item.ID).
			SetName(item.Name).SetDescription(item.Description).
			SetIconURL(item.IconURL).SetBigPicURL(item.BigPicURL).
			SetLaunchParam(item.LaunchParam).SetLaunchType(item.LaunchType).
			SetRetroarchCore(item.RetroarchCore).SetRetroarchRom(item.RetroarchRom).
			SetTitleID(item.TitleID).SetOrderNum(item.OrderNum).SetClickCount(item.ClickCount).
			Save(ctx)
		r.Updated++
	} else {
		_, err = tx.App.Create().SetID(item.ID).
			SetName(item.Name).SetDescription(item.Description).
			SetIconURL(item.IconURL).SetBigPicURL(item.BigPicURL).
			SetLaunchParam(item.LaunchParam).SetLaunchType(item.LaunchType).
			SetRetroarchCore(item.RetroarchCore).SetRetroarchRom(item.RetroarchRom).
			SetTitleID(item.TitleID).SetOrderNum(item.OrderNum).SetClickCount(item.ClickCount).
			Save(ctx)
		r.Created++
	}
	return err
}
