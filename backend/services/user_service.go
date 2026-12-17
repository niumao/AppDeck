package services

import (
	"context"
	"log"
	"strings"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/user"
)

// UserService 用户服务
type UserService struct{}

// NewUserService 创建用户服务
func NewUserService() *UserService {
	return &UserService{}
}

// FindOrCreateByOpenID 根据OpenID查找或创建用户
func (s *UserService) FindOrCreateByOpenID(openID, unionID, nickname, avatarURL string) (*ent.User, bool, error) {
	ctx := context.Background()
	existing, err := database.DB.User.Query().Where(user.Openid(openID)).Only(ctx)

	if err == nil {
		// 用户已存在，更新登录时间和用户信息
		now := time.Now()
		upd := existing.Update().SetLastLoginAt(now).SetUpdatedAt(now)

		// Update nickname: only overwrite if provided nickname is better than existing
		// Allow real nicknames to replace placeholders, but don't replace real nicknames with placeholders
		isPlaceholder := func(n string) bool {
			return n == "" || n == "微信用户" || n == "WeChat User" || strings.HasPrefix(n, "用户")
		}
		oldNickname := existing.Nickname
		newNickname := oldNickname
		if nickname != "" && (!isPlaceholder(nickname) || isPlaceholder(existing.Nickname)) {
			upd = upd.SetNickname(nickname)
			newNickname = nickname
		}
		log.Printf("[NICKNAME-DEBUG] FindOrCreate existing user=%s: old=%q, incoming=%q, isPlaceholder(old)=%v, isPlaceholder(new)=%v → saved=%q",
			existing.ID, oldNickname, nickname, isPlaceholder(oldNickname), isPlaceholder(nickname), newNickname)
		if avatarURL != "" {
			upd = upd.SetAvatarURL(avatarURL)
		}
		if unionID != "" {
			upd = upd.SetUnionid(unionID)
		}

		updated, err := upd.Save(ctx)
		if err != nil {
			return nil, false, err
		}
		return updated, false, nil
	}
	if !ent.IsNotFound(err) {
		return nil, false, err
	}

	// 创建新用户
	now := time.Now()
	created, err := database.DB.User.Create().
		SetOpenid(openID).
		SetUnionid(unionID).
		SetNickname(nickname).
		SetAvatarURL(avatarURL).
		SetStatus(1).
		SetLastLoginAt(now).
		Save(ctx)
	if err != nil {
		return nil, false, err
	}

	return created, true, nil
}

// GetByID 根据ID获取用户
func (s *UserService) GetByID(id string) (*ent.User, error) {
	u, err := database.DB.User.Get(context.Background(), id)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// GetByOpenID 根据OpenID获取用户
func (s *UserService) GetByOpenID(openID string) (*ent.User, error) {
	return database.DB.User.Query().Where(user.Openid(openID)).Only(context.Background())
}

// GetAll 获取所有用户（分页）
func (s *UserService) GetAll(page, pageSize int) ([]*ent.User, int64, error) {
	ctx := context.Background()
	total, err := database.DB.User.Query().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	users, err := database.DB.User.Query().
		Order(ent.Desc(user.FieldCreatedAt)).
		Offset(offset).
		Limit(pageSize).
		All(ctx)
	if err != nil {
		return nil, 0, err
	}

	return users, int64(total), nil
}

// UpdateUserInfo 更新用户信息
func (s *UserService) UpdateUserInfo(userID, nickname, avatarURL string) error {
	_, err := database.DB.User.UpdateOneID(userID).
		SetNickname(nickname).
		SetAvatarURL(avatarURL).
		SetUpdatedAt(time.Now()).
		Save(context.Background())
	return err
}

// UpdateStatus 更新用户状态
func (s *UserService) UpdateStatus(userID string, status int) error {
	_, err := database.DB.User.UpdateOneID(userID).SetStatus(status).Save(context.Background())
	return err
}

// UpdateAuthLevel 更新用户授权级别
func (s *UserService) UpdateAuthLevel(userID, authLevel string) error {
	_, err := database.DB.User.UpdateOneID(userID).
		SetAuthLevel(authLevel).
		SetUpdatedAt(time.Now()).
		Save(context.Background())
	return err
}

// Search 搜索用户
func (s *UserService) Search(keyword string, page, pageSize int) ([]*ent.User, int64, error) {
	ctx := context.Background()
	query := database.DB.User.Query().Where(user.NicknameContains(keyword))

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	users, err := query.Order(ent.Desc(user.FieldCreatedAt)).Offset(offset).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}

	return users, int64(total), nil
}
