package services

import (
	"context"
	"errors"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/billingplan"
	"appdeck/ent/billingsession"
)

type BillingPlanService struct{}

func NewBillingPlanService() *BillingPlanService {
	return &BillingPlanService{}
}

func (s *BillingPlanService) GetAll() ([]*ent.BillingPlan, error) {
	return database.DB.BillingPlan.Query().
		Order(ent.Desc(billingplan.FieldIsDefault), ent.Desc(billingplan.FieldCreatedAt)).
		All(context.Background())
}

func (s *BillingPlanService) GetByID(id string) (*ent.BillingPlan, error) {
	return database.DB.BillingPlan.Get(context.Background(), id)
}

func (s *BillingPlanService) Create(name string, rate int, unit string, description string, isDefault, status int) (string, error) {
	ctx := context.Background()
	if isDefault == 1 {
		database.DB.BillingPlan.Update().Where(billingplan.IsDefault(1)).SetIsDefault(0).Save(ctx)
	}

	plan, err := database.DB.BillingPlan.Create().
		SetName(name).
		SetRate(rate).
		SetUnit(unit).
		SetDescription(description).
		SetIsDefault(isDefault).
		SetStatus(status).
		Save(ctx)
	if err != nil {
		return "", err
	}

	return plan.ID, nil
}

func (s *BillingPlanService) Update(id string, updates map[string]interface{}) error {
	ctx := context.Background()
	if isDefault, ok := updates["is_default"]; ok && isDefault == 1 {
		database.DB.BillingPlan.Update().
			Where(billingplan.IDNEQ(id), billingplan.IsDefault(1)).
			SetIsDefault(0).
			Save(ctx)
	}

	builder := database.DB.BillingPlan.UpdateOneID(id)
	mut := builder.Mutation()
	for k, v := range updates {
		if err := mut.SetField(k, v); err != nil {
			return err
		}
	}
	mut.SetUpdatedAt(time.Now())
	_, err := builder.Save(ctx)
	return err
}

func (s *BillingPlanService) Delete(id string) error {
	ctx := context.Background()
	count, err := database.DB.BillingSession.Query().
		Where(billingsession.PlanID(id), billingsession.EndedAtIsNil()).
		Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return errors.New("无法删除：仍有活跃会话使用此计费方案")
	}

	return database.DB.BillingPlan.DeleteOneID(id).Exec(ctx)
}

func (s *BillingPlanService) GetDefaultPlan() (*ent.BillingPlan, error) {
	return database.DB.BillingPlan.Query().
		Where(billingplan.IsDefault(1), billingplan.Status(1)).
		Only(context.Background())
}

func (s *BillingPlanService) GetPromoPlan() (*ent.BillingPlan, error) {
	return database.DB.BillingPlan.Query().
		Where(billingplan.Status(1)).
		Order(ent.Asc(billingplan.FieldRate)).
		First(context.Background())
}
