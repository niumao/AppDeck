package services

import (
	"context"
	"errors"
	"math"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/rechargeorder"
	"appdeck/ent/user"
	"appdeck/models"
)

type RefundService struct{}

func NewRefundService() *RefundService {
	return &RefundService{}
}

type RefundPreview struct {
	OrderID            string `json:"order_id"`
	Scope              string `json:"scope"`
	OriginalPriceCents int    `json:"original_price_cents"`
	ConsumedValue      int    `json:"consumed_value"`
	RefundableCents    int    `json:"refundable_cents"`
	AlreadyRefunded    int    `json:"already_refunded"`
}

// unitToMinutes converts rate unit to minutes
func unitToMinutes(unit string) int {
	switch unit {
	case "minute":
		return 1
	case "hour":
		return 60
	case "day":
		return 1440
	default:
		return 60 // default to hour
	}
}

// PreviewRefund calculates refund amount without executing
func (s *RefundService) PreviewRefund(orderID string) (*RefundPreview, error) {
	order, err := database.DB.RechargeOrder.Get(context.Background(), orderID)
	if err != nil {
		return nil, err
	}

	// Check if order is paid
	if order.Status != models.RechargeOrderStatusPaid {
		return nil, errors.New("order is not paid")
	}

	preview := &RefundPreview{
		OrderID:            orderID,
		Scope:              order.Scope,
		OriginalPriceCents: order.AmountCents,
		AlreadyRefunded:    order.RefundedCents,
	}

	if order.Scope == "tenant" {
		// Tenant refund calculation
		consumedMinutes := order.MinutesCredited - order.MinutesRemaining
		ratePerMinute := float64(order.StandardRateSnapshot) / float64(unitToMinutes(order.StandardUnitSnapshot))
		consumedValue := int(math.Ceil(float64(consumedMinutes) * ratePerMinute))

		refund := order.AmountCents - consumedValue - order.RefundedCents
		if refund < 0 {
			refund = 0
		}

		preview.ConsumedValue = consumedValue
		preview.RefundableCents = refund
	} else {
		// Global refund calculation
		if order.RealCentsRemaining == 0 {
			preview.ConsumedValue = order.RealCents
			preview.RefundableCents = 0
		} else {
			consumedValue := order.RealCents - order.RealCentsRemaining
			refund := order.RealCentsRemaining
			maxRefund := order.AmountCents - order.RefundedCents
			if refund > maxRefund {
				refund = maxRefund
			}

			preview.ConsumedValue = consumedValue
			preview.RefundableCents = refund
		}
	}

	return preview, nil
}

// ProcessRefund executes the refund in a transaction
func (s *RefundService) ProcessRefund(orderID string) (*RefundPreview, error) {
	// First get preview to validate
	preview, err := s.PreviewRefund(orderID)
	if err != nil {
		return nil, err
	}

	if preview.RefundableCents <= 0 {
		return nil, errors.New("no refundable amount")
	}

	ctx := context.Background()
	err = ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		// Lock and reload order
		order, err := tx.RechargeOrder.Query().
			Where(rechargeorder.ID(orderID)).
			ForUpdate().
			Only(ctx)
		if err != nil {
			return err
		}

		refundAmount := preview.RefundableCents

		if order.Scope == "tenant" {
			// Tenant refund: remove minutes_remaining from UserTenantBalance
			if order.TenantID != nil && order.MinutesRemaining > 0 {
				tenantBalanceService := NewTenantBalanceService()
				if err := tenantBalanceService.RemoveMinutes(tx, ctx, order.UserID, *order.TenantID, order.MinutesRemaining); err != nil {
					return err
				}
			}

			// Update order: set minutes_remaining to 0, update refunded_cents and refund_status
			newRefundedCents := order.RefundedCents + refundAmount
			refundStatus := "full"
			if newRefundedCents < order.AmountCents {
				refundStatus = "partial"
			}

			if _, err := order.Update().
				SetMinutesRemaining(0).
				SetRefundedCents(newRefundedCents).
				SetRefundStatus(refundStatus).
				Save(ctx); err != nil {
				return err
			}

			// Create balance log
			builder := tx.BalanceLog.Create().
				SetUserID(order.UserID).
				SetType("refund").
				SetScope("tenant").
				SetAmountCents(refundAmount).
				SetOrderID(orderID).
				SetRemark("Tenant package refund")
			if order.TenantID != nil {
				builder = builder.SetTenantID(*order.TenantID)
			}
			if _, err := builder.Save(ctx); err != nil {
				return err
			}

		} else {
			// Global refund: deduct from user balance, remove proportional bonus
			u, err := tx.User.Query().Where(user.ID(order.UserID)).ForUpdate().Only(ctx)
			if err != nil {
				return err
			}

			// Deduct refund from user.balance_cents
			newBalance := u.BalanceCents - refundAmount
			if newBalance < 0 {
				newBalance = 0
			}

			// Remove proportional bonus
			bonusToRemove := 0
			if order.RealCents > 0 {
				bonusRatio := float64(order.BonusCents) / float64(order.RealCents)
				bonusToRemove = int(math.Floor(float64(refundAmount) * bonusRatio))
				if bonusToRemove > u.BonusBalanceCents {
					bonusToRemove = u.BonusBalanceCents
				}
			}

			newBonusBalance := u.BonusBalanceCents - bonusToRemove
			if newBonusBalance < 0 {
				newBonusBalance = 0
			}

			if _, err := u.Update().
				SetBalanceCents(newBalance).
				SetBonusBalanceCents(newBonusBalance).
				Save(ctx); err != nil {
				return err
			}

			// Update order
			newRefundedCents := order.RefundedCents + refundAmount
			refundStatus := "full"
			if newRefundedCents < order.AmountCents {
				refundStatus = "partial"
			}

			if _, err := order.Update().
				SetRealCentsRemaining(0).
				SetRefundedCents(newRefundedCents).
				SetRefundStatus(refundStatus).
				Save(ctx); err != nil {
				return err
			}

			// Create balance log
			if _, err := tx.BalanceLog.Create().
				SetUserID(order.UserID).
				SetType("refund").
				SetScope("global").
				SetBalanceType("real").
				SetAmountCents(-refundAmount).
				SetBalanceBeforeCents(u.BalanceCents).
				SetBalanceAfterCents(newBalance).
				SetOrderID(orderID).
				SetRemark("Global package refund").
				Save(ctx); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return preview, nil
}
