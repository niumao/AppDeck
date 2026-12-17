package services

import (
	"context"
	"errors"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/rechargeorder"
	"appdeck/ent/usertenantbalance"
	"appdeck/models"
)

type TenantBalanceService struct{}

func NewTenantBalanceService() *TenantBalanceService {
	return &TenantBalanceService{}
}

// GetOrCreateBalance gets or creates a user tenant balance record
func (s *TenantBalanceService) GetOrCreateBalance(userID, tenantID string) (*ent.UserTenantBalance, error) {
	ctx := context.Background()
	balance, err := database.DB.UserTenantBalance.Query().
		Where(usertenantbalance.UserID(userID), usertenantbalance.TenantID(tenantID)).
		Only(ctx)

	if err != nil {
		if ent.IsNotFound(err) {
			return database.DB.UserTenantBalance.Create().
				SetUserID(userID).
				SetTenantID(tenantID).
				SetBalanceMinutes(0).
				Save(ctx)
		}
		return nil, err
	}

	return balance, nil
}

// AddMinutes adds minutes to user tenant balance (within transaction)
func (s *TenantBalanceService) AddMinutes(tx *ent.Tx, ctx context.Context, userID, tenantID string, minutes int, orderID string) error {
	// Lock and get or create balance
	balance, err := tx.UserTenantBalance.Query().
		Where(usertenantbalance.UserID(userID), usertenantbalance.TenantID(tenantID)).
		ForUpdate().
		Only(ctx)

	if err != nil {
		if ent.IsNotFound(err) {
			_, err := tx.UserTenantBalance.Create().
				SetUserID(userID).
				SetTenantID(tenantID).
				SetBalanceMinutes(minutes).
				Save(ctx)
			return err
		}
		return err
	}

	// Update existing balance
	_, err = balance.Update().SetBalanceMinutes(balance.BalanceMinutes + minutes).Save(ctx)
	return err
}

// DeductMinute deducts 1 minute from user tenant balance and updates FIFO order tracking (within transaction)
func (s *TenantBalanceService) DeductMinute(tx *ent.Tx, ctx context.Context, userID, tenantID string) error {
	// Lock balance row
	balance, err := tx.UserTenantBalance.Query().
		Where(usertenantbalance.UserID(userID), usertenantbalance.TenantID(tenantID)).
		ForUpdate().
		Only(ctx)
	if err != nil {
		return err
	}

	// Check if balance is sufficient
	if balance.BalanceMinutes <= 0 {
		return errors.New("insufficient tenant balance")
	}

	// Deduct from balance
	if _, err := balance.Update().SetBalanceMinutes(balance.BalanceMinutes - 1).Save(ctx); err != nil {
		return err
	}

	// FIFO: find oldest tenant order with minutes_remaining > 0 and decrement
	order, err := tx.RechargeOrder.Query().
		Where(
			rechargeorder.Scope("tenant"),
			rechargeorder.TenantID(tenantID),
			rechargeorder.UserID(userID),
			rechargeorder.Status(models.RechargeOrderStatusPaid),
			rechargeorder.MinutesRemainingGT(0),
		).
		Order(ent.Asc(rechargeorder.FieldCreatedAt)).
		ForUpdate().
		First(ctx)
	if err != nil {
		// If no order found, it's okay - balance may have been admin-adjusted
		if ent.IsNotFound(err) {
			return nil
		}
		return err
	}

	// Decrement minutes_remaining on this order
	_, err = order.Update().SetMinutesRemaining(order.MinutesRemaining - 1).Save(ctx)
	return err
}

// GetBalance returns the current balance in minutes for a user-tenant pair
func (s *TenantBalanceService) GetBalance(userID, tenantID string) (int, error) {
	balance, err := database.DB.UserTenantBalance.Query().
		Where(usertenantbalance.UserID(userID), usertenantbalance.TenantID(tenantID)).
		Only(context.Background())

	if err != nil {
		if ent.IsNotFound(err) {
			return 0, nil
		}
		return 0, err
	}

	return balance.BalanceMinutes, nil
}

// RemoveMinutes removes minutes from balance (for refunds, within transaction)
func (s *TenantBalanceService) RemoveMinutes(tx *ent.Tx, ctx context.Context, userID, tenantID string, minutes int) error {
	// Lock balance row
	balance, err := tx.UserTenantBalance.Query().
		Where(usertenantbalance.UserID(userID), usertenantbalance.TenantID(tenantID)).
		ForUpdate().
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			// No balance to remove from, that's okay
			return nil
		}
		return err
	}

	// Subtract minutes, floor at 0
	newBalance := balance.BalanceMinutes - minutes
	if newBalance < 0 {
		newBalance = 0
	}

	_, err = balance.Update().SetBalanceMinutes(newBalance).Save(ctx)
	return err
}
