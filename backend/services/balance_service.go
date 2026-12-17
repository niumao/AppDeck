package services

import (
	"context"
	"errors"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/balancelog"
	"appdeck/ent/rechargeorder"
	"appdeck/ent/user"
	"appdeck/models"
)

// BalanceService 余额服务
type BalanceService struct{}

// NewBalanceService 创建余额服务
func NewBalanceService() *BalanceService {
	return &BalanceService{}
}

// GetBalance 获取用户余额信息
func (s *BalanceService) GetBalance(userID string) (*ent.User, error) {
	return database.DB.User.Get(context.Background(), userID)
}

// HasValidBalance 检查用户是否有有效余额
func (s *BalanceService) HasValidBalance(userID string) (bool, error) {
	u, err := s.GetBalance(userID)
	if err != nil {
		return false, err
	}
	return u.HasValidBalance(), nil
}

// ExtendBalance 延长用户余额时间
func (s *BalanceService) ExtendBalance(userID string, minutes int, orderID *string, logType string, remark string) error {
	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		u, err := tx.User.Get(ctx, userID)
		if err != nil {
			return err
		}

		// 计算新的过期时间
		var balanceBefore *time.Time
		var newExpiry time.Time

		if u.BalanceExpiry != nil {
			balanceBefore = u.BalanceExpiry
			// 如果还有余额，在现有基础上延长
			if u.BalanceExpiry.After(time.Now()) {
				newExpiry = u.BalanceExpiry.Add(time.Duration(minutes) * time.Minute)
			} else {
				// 已过期，从现在开始计算
				newExpiry = time.Now().Add(time.Duration(minutes) * time.Minute)
			}
		} else {
			// 首次充值
			newExpiry = time.Now().Add(time.Duration(minutes) * time.Minute)
		}

		if _, err := u.Update().SetBalanceExpiry(newExpiry).Save(ctx); err != nil {
			return err
		}

		// 记录余额日志
		builder := tx.BalanceLog.Create().
			SetUserID(userID).
			SetType(logType).
			SetDeltaMinutes(minutes).
			SetBalanceAfter(newExpiry).
			SetRemark(remark)
		if balanceBefore != nil {
			builder = builder.SetBalanceBefore(*balanceBefore)
		}
		if orderID != nil {
			builder = builder.SetOrderID(*orderID)
		}
		_, err = builder.Save(ctx)
		return err
	})
}

// AdminAdjustBalance 管理员调整余额
func (s *BalanceService) AdminAdjustBalance(userID string, minutes int, adminID string, remark string) error {
	return s.ExtendBalance(userID, minutes, nil, models.BalanceLogTypeAdminAdjust, remark)
}

// AdminAdjustBalanceCents 管理员调整余额（按分计，默认调整实际余额）
func (s *BalanceService) AdminAdjustBalanceCents(userID string, amountCents int, adminID string, remark string) error {
	return s.AdminAdjustBalanceCentsWithType(userID, amountCents, "real", adminID, remark)
}

// AdminAdjustBalanceCentsWithType 管理员调整余额（按分计，指定余额类型）
func (s *BalanceService) AdminAdjustBalanceCentsWithType(userID string, amountCents int, balanceType string, adminID string, remark string) error {
	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		// 获取当前用户（加行锁防止并发问题）
		u, err := tx.User.Query().Where(user.ID(userID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}

		balanceBefore := u.BalanceCents
		bonusBalanceBefore := u.BonusBalanceCents
		newBalance := balanceBefore
		newBonusBalance := bonusBalanceBefore

		// Determine which balance to adjust
		if balanceType == "bonus" {
			newBonusBalance += amountCents
			if newBonusBalance < 0 {
				return errors.New("余额不足")
			}
		} else {
			// Default to real balance for backward compatibility
			newBalance += amountCents
			if newBalance < 0 {
				return errors.New("余额不足")
			}
		}

		if _, err := u.Update().
			SetBalanceCents(newBalance).
			SetBonusBalanceCents(newBonusBalance).
			Save(ctx); err != nil {
			return err
		}

		// 记录余额日志
		_, err = tx.BalanceLog.Create().
			SetUserID(userID).
			SetType(models.BalanceLogTypeAdminAdjust).
			SetAmountCents(amountCents).
			SetBalanceBeforeCents(balanceBefore).
			SetBalanceAfterCents(newBalance).
			SetAdminID(adminID).
			SetRemark(remark).
			Save(ctx)
		return err
	})
}

// GetBalanceLogs 获取用户余额日志
func (s *BalanceService) GetBalanceLogs(userID string, page, pageSize int) ([]*ent.BalanceLog, int64, error) {
	ctx := context.Background()
	query := database.DB.BalanceLog.Query().Where(balancelog.UserID(userID))

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	logs, err := query.Order(ent.Desc(balancelog.FieldCreatedAt)).Offset(offset).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}

	return logs, int64(total), nil
}

// AddBalance 增加用户余额（充值使用）
func (s *BalanceService) AddBalance(userID string, amountCents int, orderID *string, logType string, remark string) error {
	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		// 获取当前用户（加行锁防止并发问题）
		u, err := tx.User.Query().Where(user.ID(userID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}

		balanceBefore := u.BalanceCents
		newBalance := balanceBefore + amountCents

		if _, err := u.Update().SetBalanceCents(newBalance).Save(ctx); err != nil {
			return err
		}

		// 记录余额日志
		builder := tx.BalanceLog.Create().
			SetUserID(userID).
			SetType(logType).
			SetAmountCents(amountCents).
			SetBalanceBeforeCents(balanceBefore).
			SetBalanceAfterCents(newBalance).
			SetRemark(remark)
		if orderID != nil {
			builder = builder.SetOrderID(*orderID)
		}
		_, err = builder.Save(ctx)
		return err
	})
}

// AddBalanceSplit 增加用户余额（分别记录实际金额和赠送金额）
func (s *BalanceService) AddBalanceSplit(userID string, realAmountCents int, bonusAmountCents int, orderID *string, logType string, remark string) error {
	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		// 获取当前用户（加行锁防止并发问题）
		u, err := tx.User.Query().Where(user.ID(userID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}

		balanceBefore := u.BalanceCents
		bonusBalanceBefore := u.BonusBalanceCents
		newBalance := balanceBefore + realAmountCents
		newBonusBalance := bonusBalanceBefore + bonusAmountCents

		if _, err := u.Update().
			SetBalanceCents(newBalance).
			SetBonusBalanceCents(newBonusBalance).
			Save(ctx); err != nil {
			return err
		}

		// 记录余额日志 - real balance
		if realAmountCents > 0 {
			builder := tx.BalanceLog.Create().
				SetUserID(userID).
				SetType(logType).
				SetScope("global").
				SetBalanceType("real").
				SetAmountCents(realAmountCents).
				SetBalanceBeforeCents(balanceBefore).
				SetBalanceAfterCents(newBalance).
				SetRemark(remark)
			if orderID != nil {
				builder = builder.SetOrderID(*orderID)
			}
			if _, err := builder.Save(ctx); err != nil {
				return err
			}
		}

		// 记录余额日志 - bonus balance
		if bonusAmountCents > 0 {
			builder := tx.BalanceLog.Create().
				SetUserID(userID).
				SetType(logType).
				SetScope("global").
				SetBalanceType("bonus").
				SetAmountCents(bonusAmountCents).
				SetBalanceBeforeCents(bonusBalanceBefore).
				SetBalanceAfterCents(newBonusBalance).
				SetRemark(remark)
			if orderID != nil {
				builder = builder.SetOrderID(*orderID)
			}
			if _, err := builder.Save(ctx); err != nil {
				return err
			}
		}

		return nil
	})
}

// DeductBalance 扣减用户余额（优先扣除实际余额，不足时再扣赠送余额）
func (s *BalanceService) DeductBalance(userID string, amountCents int, logType string, orderID string, adminID *string, remark string) error {
	ctx := context.Background()
	return ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		// 获取当前用户（加行锁防止并发问题）
		u, err := tx.User.Query().Where(user.ID(userID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}

		balanceBefore := u.BalanceCents
		bonusBalanceBefore := u.BonusBalanceCents
		totalBefore := balanceBefore + bonusBalanceBefore

		// Check if total balance is sufficient
		if totalBefore < amountCents {
			return errors.New("余额不足")
		}

		// Two-tier deduction: real balance first, then bonus
		newBalance := balanceBefore
		newBonusBalance := bonusBalanceBefore
		remaining := amountCents

		// Deduct from real balance first
		if newBalance > 0 {
			if newBalance >= remaining {
				newBalance -= remaining
				remaining = 0
			} else {
				remaining -= newBalance
				newBalance = 0
			}
		}

		// Deduct from bonus balance if needed
		if remaining > 0 {
			newBonusBalance -= remaining
			remaining = 0
		}

		// Calculate how much real balance was deducted
		realDeducted := balanceBefore - newBalance

		if _, err := u.Update().
			SetBalanceCents(newBalance).
			SetBonusBalanceCents(newBonusBalance).
			Save(ctx); err != nil {
			return err
		}

		// FIFO: decrement real_cents_remaining on oldest global orders
		if realDeducted > 0 {
			remainingReal := realDeducted
			orders, err := tx.RechargeOrder.Query().
				Where(
					rechargeorder.Scope("global"),
					rechargeorder.UserID(userID),
					rechargeorder.Status(models.RechargeOrderStatusPaid),
					rechargeorder.RealCentsRemainingGT(0),
				).
				Order(ent.Asc(rechargeorder.FieldCreatedAt)).
				ForUpdate().
				All(ctx)
			if err != nil {
				return err
			}
			for _, o := range orders {
				if remainingReal <= 0 {
					break
				}
				deduct := remainingReal
				if deduct > o.RealCentsRemaining {
					deduct = o.RealCentsRemaining
				}
				if _, err := o.Update().AddRealCentsRemaining(-deduct).Save(ctx); err != nil {
					return err
				}
				remainingReal -= deduct
			}
		}

		// 记录余额日志
		orderIDPtr := &orderID
		if orderID == "" {
			orderIDPtr = nil
		}

		// If we deducted real balance, log it
		if realDeducted > 0 {
			builder := tx.BalanceLog.Create().
				SetUserID(userID).
				SetType(logType).
				SetScope("global").
				SetBalanceType("real").
				SetAmountCents(-realDeducted). // 负数表示扣减
				SetBalanceBeforeCents(balanceBefore).
				SetBalanceAfterCents(newBalance).
				SetRemark(remark)
			if orderIDPtr != nil {
				builder = builder.SetOrderID(*orderIDPtr)
			}
			if adminID != nil {
				builder = builder.SetAdminID(*adminID)
			}
			if _, err := builder.Save(ctx); err != nil {
				return err
			}
		}

		// If we deducted bonus balance, log it separately
		bonusDeducted := bonusBalanceBefore - newBonusBalance
		if bonusDeducted > 0 {
			builder := tx.BalanceLog.Create().
				SetUserID(userID).
				SetType(logType).
				SetScope("global").
				SetBalanceType("bonus").
				SetAmountCents(-bonusDeducted). // 负数表示扣减
				SetBalanceBeforeCents(bonusBalanceBefore).
				SetBalanceAfterCents(newBonusBalance).
				SetRemark(remark)
			if orderIDPtr != nil {
				builder = builder.SetOrderID(*orderIDPtr)
			}
			if adminID != nil {
				builder = builder.SetAdminID(*adminID)
			}
			if _, err := builder.Save(ctx); err != nil {
				return err
			}
		}

		return nil
	})
}
