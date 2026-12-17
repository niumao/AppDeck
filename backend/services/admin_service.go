package services

import (
	"context"
	"errors"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/admin"

	"golang.org/x/crypto/bcrypt"
)

type AdminService struct{}

func NewAdminService() *AdminService {
	return &AdminService{}
}

// FindByUsername 根据用户名查找管理员
func (s *AdminService) FindByUsername(username string) (*ent.Admin, error) {
	return database.DB.Admin.Query().Where(admin.Username(username)).Only(context.Background())
}

// FindByID 根据ID查找管理员
func (s *AdminService) FindByID(id string) (*ent.Admin, error) {
	return database.DB.Admin.Get(context.Background(), id)
}

// Create 创建管理员
func (s *AdminService) Create(username, password, displayName string) (*ent.Admin, error) {
	ctx := context.Background()
	count, err := database.DB.Admin.Query().Where(admin.Username(username)).Count(ctx)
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

	return database.DB.Admin.Create().
		SetUsername(username).
		SetPassword(string(hashedPassword)).
		SetDisplayName(displayName).
		SetStatus(1).
		Save(ctx)
}

// VerifyPassword 验证密码
func (s *AdminService) VerifyPassword(a *ent.Admin, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(a.Password), []byte(password)) == nil
}
