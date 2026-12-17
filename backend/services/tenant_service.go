package services

import (
	"context"
	"errors"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/registereddevice"
	"appdeck/ent/tenant"

	"golang.org/x/crypto/bcrypt"
)

type TenantService struct{}

var tenantServiceInstance *TenantService

func GetTenantService() *TenantService {
	if tenantServiceInstance == nil {
		tenantServiceInstance = &TenantService{}
	}
	return tenantServiceInstance
}

func (s *TenantService) Create(username, password, displayName, phone string) (*ent.Tenant, error) {
	ctx := context.Background()
	count, err := database.DB.Tenant.Query().Where(tenant.Username(username)).Count(ctx)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, errors.New("username already exists")
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	return database.DB.Tenant.Create().
		SetUsername(username).
		SetPassword(string(hashedPassword)).
		SetDisplayName(displayName).
		SetPhone(phone).
		SetStatus(1).
		Save(ctx)
}

func (s *TenantService) FindByUsername(username string) (*ent.Tenant, error) {
	return database.DB.Tenant.Query().Where(tenant.Username(username)).Only(context.Background())
}

func (s *TenantService) FindByID(id string) (*ent.Tenant, error) {
	return database.DB.Tenant.Get(context.Background(), id)
}

func (s *TenantService) VerifyPassword(t *ent.Tenant, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(t.Password), []byte(password)) == nil
}

func (s *TenantService) GetAll(page, limit int, search string) ([]*ent.Tenant, int64, error) {
	ctx := context.Background()
	query := database.DB.Tenant.Query()
	if search != "" {
		query = query.Where(tenant.Or(
			tenant.UsernameContains(search),
			tenant.DisplayNameContains(search),
			tenant.PhoneContains(search),
		))
	}

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	tenants, err := query.Order(ent.Desc(tenant.FieldCreatedAt)).Offset(offset).Limit(limit).All(ctx)
	if err != nil {
		return nil, 0, err
	}

	return tenants, int64(total), nil
}

func (s *TenantService) GetAllActive() ([]*ent.Tenant, error) {
	return database.DB.Tenant.Query().
		Where(tenant.Status(1)).
		Order(ent.Asc(tenant.FieldDisplayName)).
		All(context.Background())
}

func (s *TenantService) Update(id, displayName, phone string) error {
	_, err := database.DB.Tenant.UpdateOneID(id).
		SetDisplayName(displayName).
		SetPhone(phone).
		Save(context.Background())
	if ent.IsNotFound(err) {
		return errors.New("TENANT_NOT_FOUND")
	}
	return err
}

func (s *TenantService) UpdatePassword(id, newPassword string) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = database.DB.Tenant.UpdateOneID(id).SetPassword(string(hashedPassword)).Save(context.Background())
	if ent.IsNotFound(err) {
		return errors.New("TENANT_NOT_FOUND")
	}
	return err
}

func (s *TenantService) UpdateStatus(id string, status int) error {
	_, err := database.DB.Tenant.UpdateOneID(id).SetStatus(status).Save(context.Background())
	if ent.IsNotFound(err) {
		return errors.New("TENANT_NOT_FOUND")
	}
	return err
}

func (s *TenantService) Delete(id string) error {
	ctx := context.Background()
	database.DB.RegisteredDevice.Update().
		Where(registereddevice.TenantID(id)).
		ClearTenantID().
		Save(ctx)

	err := database.DB.Tenant.DeleteOneID(id).Exec(ctx)
	if ent.IsNotFound(err) {
		return errors.New("TENANT_NOT_FOUND")
	}
	return err
}

func (s *TenantService) UpdateBillingConfig(id string, planSetID *string, globalEnabled *int, freePlay *int) error {
	upd := database.DB.Tenant.UpdateOneID(id)
	changed := false
	if planSetID != nil {
		changed = true
		if *planSetID == "" {
			upd = upd.ClearPlanSetID()
		} else {
			upd = upd.SetPlanSetID(*planSetID)
		}
	}
	if globalEnabled != nil {
		changed = true
		upd = upd.SetGlobalEnabled(*globalEnabled)
	}
	if freePlay != nil {
		changed = true
		upd = upd.SetFreePlay(*freePlay)
	}
	if !changed {
		return nil
	}
	_, err := upd.Save(context.Background())
	if ent.IsNotFound(err) {
		return errors.New("TENANT_NOT_FOUND")
	}
	return err
}
