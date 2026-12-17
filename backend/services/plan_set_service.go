package services

import (
	"context"
	"errors"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/billingplan"
	"appdeck/ent/billingsession"
	"appdeck/ent/planset"
)

type PlanSetService struct{}

func NewPlanSetService() *PlanSetService {
	return &PlanSetService{}
}

// GetAll returns all plan sets with pagination and search
func (s *PlanSetService) GetAll(page, limit int, search string) ([]*ent.PlanSet, int64, error) {
	ctx := context.Background()
	query := database.DB.PlanSet.Query().Where(planset.DeletedAtIsNil())
	if search != "" {
		query = query.Where(planset.Or(
			planset.NameContains(search),
			planset.DescriptionContains(search),
		))
	}

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	planSets, err := query.
		Order(ent.Desc(planset.FieldCreatedAt)).
		WithStandardPlan().
		WithGlobalRatePlan().
		WithPlans().
		Offset(offset).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, 0, err
	}

	return planSets, int64(total), nil
}

// GetByID returns a single plan set by ID with preloads
func (s *PlanSetService) GetByID(id string) (*ent.PlanSet, error) {
	return database.DB.PlanSet.Query().
		Where(planset.ID(id)).
		WithStandardPlan().
		WithGlobalRatePlan().
		WithPlans().
		Only(context.Background())
}

// Create creates a new plan set
func (s *PlanSetService) Create(name, description string, isDefault int) (string, error) {
	ctx := context.Background()
	ps, err := ent.WithTxResult(ctx, database.DB, func(tx *ent.Tx) (*ent.PlanSet, error) {
		if isDefault == 1 {
			if _, err := tx.PlanSet.Update().
				Where(planset.IsDefault(1)).
				SetIsDefault(0).
				Save(ctx); err != nil {
				return nil, err
			}
		}

		return tx.PlanSet.Create().
			SetName(name).
			SetDescription(description).
			SetIsDefault(isDefault).
			SetStatus(1).
			Save(ctx)
	})
	if err != nil {
		return "", err
	}
	return ps.ID, nil
}

// Update updates plan set fields. updates keys are ent field names
// (name, description, is_default, standard_plan_id, global_rate_plan_id, status);
// a nil value clears the field.
func (s *PlanSetService) Update(id string, updates map[string]interface{}) error {
	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		if val, ok := updates["is_default"]; ok && val == 1 {
			if _, err := tx.PlanSet.Update().
				Where(planset.IsDefault(1), planset.IDNEQ(id)).
				SetIsDefault(0).
				Save(ctx); err != nil {
				return err
			}
		}

		if standardPlanID, ok := updates["standard_plan_id"]; ok && standardPlanID != nil {
			count, err := tx.BillingPlan.Query().
				Where(billingplan.ID(standardPlanID.(string)), billingplan.PlanSetID(id)).
				Count(ctx)
			if err != nil {
				return err
			}
			if count == 0 {
				return errors.New("standard plan must belong to this plan set")
			}
		}

		if globalRatePlanID, ok := updates["global_rate_plan_id"]; ok && globalRatePlanID != nil {
			count, err := tx.BillingPlan.Query().
				Where(billingplan.ID(globalRatePlanID.(string)), billingplan.PlanSetID(id)).
				Count(ctx)
			if err != nil {
				return err
			}
			if count == 0 {
				return errors.New("global rate plan must belong to this plan set")
			}
		}

		builder := tx.PlanSet.UpdateOneID(id)
		mut := builder.Mutation()
		for k, v := range updates {
			if v == nil {
				if err := mut.ClearField(k); err != nil {
					return err
				}
				continue
			}
			if err := mut.SetField(k, v); err != nil {
				return err
			}
		}
		if _, err := builder.Save(ctx); err != nil {
			if ent.IsNotFound(err) {
				return errors.New("PLAN_SET_NOT_FOUND")
			}
			return err
		}
		return nil
	})
}

// UpdateStatus updates plan set status
func (s *PlanSetService) UpdateStatus(id string, status int) error {
	ctx := context.Background()
	if status == 0 {
		ps, err := database.DB.PlanSet.Get(ctx, id)
		if err != nil {
			return err
		}
		if ps.IsDefault == 1 {
			return errors.New("cannot disable default plan set")
		}
	}

	_, err := database.DB.PlanSet.UpdateOneID(id).SetStatus(status).Save(ctx)
	if ent.IsNotFound(err) {
		return errors.New("PLAN_SET_NOT_FOUND")
	}
	return err
}

// GetDefaultPlanSet returns the default plan set with plans preloaded
func (s *PlanSetService) GetDefaultPlanSet() (*ent.PlanSet, error) {
	return database.DB.PlanSet.Query().
		Where(planset.IsDefault(1)).
		WithStandardPlan().
		WithGlobalRatePlan().
		WithPlans().
		Only(context.Background())
}

// GetActivePlanSets returns all active plan sets for dropdowns
func (s *PlanSetService) GetActivePlanSets() ([]*ent.PlanSet, error) {
	return database.DB.PlanSet.Query().
		Where(planset.Status(1)).
		Order(ent.Asc(planset.FieldName)).
		All(context.Background())
}

// AddPlanToSet creates a new billing plan within this plan set
func (s *PlanSetService) AddPlanToSet(planSetID, name string, rate int, unit, planType string, priceCents, givesMinutes int, description string, status int) (string, error) {
	ctx := context.Background()
	if _, err := database.DB.PlanSet.Get(ctx, planSetID); err != nil {
		return "", err
	}

	plan, err := database.DB.BillingPlan.Create().
		SetName(name).
		SetRate(rate).
		SetUnit(unit).
		SetPlanSetID(planSetID).
		SetType(planType).
		SetPriceCents(priceCents).
		SetGivesMinutes(givesMinutes).
		SetDescription(description).
		SetStatus(status).
		Save(ctx)
	if err != nil {
		return "", err
	}

	return plan.ID, nil
}

// DeletePlan removes a plan from the set (with validation)
func (s *PlanSetService) DeletePlan(planID string) error {
	ctx := context.Background()

	countStandard, err := database.DB.PlanSet.Query().Where(planset.StandardPlanID(planID)).Count(ctx)
	if err != nil {
		return err
	}
	if countStandard > 0 {
		return errors.New("cannot delete plan: it is set as standard plan in a plan set")
	}

	countGlobal, err := database.DB.PlanSet.Query().Where(planset.GlobalRatePlanID(planID)).Count(ctx)
	if err != nil {
		return err
	}
	if countGlobal > 0 {
		return errors.New("cannot delete plan: it is set as global rate plan in a plan set")
	}

	countSessions, err := database.DB.BillingSession.Query().
		Where(billingsession.PlanID(planID), billingsession.EndedAtIsNil()).
		Count(ctx)
	if err != nil {
		return err
	}
	if countSessions > 0 {
		return errors.New("cannot delete plan: it has active sessions")
	}

	err = database.DB.BillingPlan.DeleteOneID(planID).Exec(ctx)
	if ent.IsNotFound(err) {
		return errors.New("PLAN_NOT_FOUND")
	}
	return err
}

// ResolvePlanSetForTenant returns the plan set for a tenant, fallback to default
func (s *PlanSetService) ResolvePlanSetForTenant(tenantID string) (*ent.PlanSet, error) {
	ctx := context.Background()
	t, err := database.DB.Tenant.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	if t.PlanSetID != nil {
		ps, err := database.DB.PlanSet.Query().
			Where(planset.ID(*t.PlanSetID), planset.Status(1)).
			WithStandardPlan().
			WithGlobalRatePlan().
			WithPlans().
			Only(ctx)
		if err == nil {
			return ps, nil
		}
		// If assigned plan set is not found or disabled, fall through to default
	}

	defaultPlanSet, err := s.GetDefaultPlanSet()
	if err != nil {
		return nil, err
	}

	if !defaultPlanSet.IsActive() {
		return nil, errors.New("default plan set is disabled")
	}

	return defaultPlanSet, nil
}

// Delete soft-deletes a plan set
func (s *PlanSetService) Delete(id string) error {
	ctx := context.Background()
	ps, err := database.DB.PlanSet.Get(ctx, id)
	if err != nil {
		return errors.New("PLAN_SET_NOT_FOUND")
	}
	if ps.IsDefault == 1 {
		return errors.New("cannot delete default plan set")
	}

	_, err = ps.Update().SetDeletedAt(time.Now()).Save(ctx)
	return err
}

// GetDeleted returns all soft-deleted plan sets
func (s *PlanSetService) GetDeleted() ([]*ent.PlanSet, error) {
	return database.DB.PlanSet.Query().
		Where(planset.DeletedAtNotNil()).
		WithStandardPlan().
		WithGlobalRatePlan().
		WithPlans().
		Order(ent.Desc(planset.FieldDeletedAt)).
		All(context.Background())
}

// Recover restores a soft-deleted plan set
func (s *PlanSetService) Recover(id string) error {
	n, err := database.DB.PlanSet.Update().
		Where(planset.ID(id), planset.DeletedAtNotNil()).
		ClearDeletedAt().
		Save(context.Background())
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("PLAN_SET_NOT_FOUND")
	}
	return nil
}
