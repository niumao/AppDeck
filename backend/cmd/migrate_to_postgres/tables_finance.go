package main

import (
	"context"
	"database/sql"

	"appdeck/ent"
)

func migrateRechargeOrders(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, user_id, order_no, wx_transaction_id, package_id, package_name,
		amount_cents, bonus_cents, total_credit_cents, status, scope, tenant_id, plan_set_id, plan_id,
		standard_rate_snapshot, standard_unit_snapshot, minutes_credited, minutes_remaining, real_cents,
		real_cents_remaining, refunded_cents, refund_status, qr_code_url, created_at, paid_at, expires_at
		FROM recharge_orders`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, userID, orderNo, wxTransactionID, packageID, packageName string
		var amountCents, bonusCents, totalCreditCents, status int
		var scope, standardUnitSnapshot, refundStatus, qrCodeURL string
		var standardRateSnapshot, minutesCredited, minutesRemaining, realCents, realCentsRemaining, refundedCents int
		var tenantID, planSetID, planID sql.NullString
		var createdAt, paidAt, expiresAt sql.NullTime
		if err := rows.Scan(&id, &userID, &orderNo, &wxTransactionID, &packageID, &packageName,
			&amountCents, &bonusCents, &totalCreditCents, &status, &scope, &tenantID, &planSetID, &planID,
			&standardRateSnapshot, &standardUnitSnapshot, &minutesCredited, &minutesRemaining, &realCents,
			&realCentsRemaining, &refundedCents, &refundStatus, &qrCodeURL, &createdAt, &paidAt, &expiresAt); err != nil {
			return migrated, total, err
		}

		b := client.RechargeOrder.Create().SetID(id).SetUserID(userID).SetOrderNo(orderNo).
			SetWxTransactionID(wxTransactionID).SetPackageID(packageID).SetPackageName(packageName).
			SetAmountCents(amountCents).SetBonusCents(bonusCents).SetTotalCreditCents(totalCreditCents).
			SetStatus(status).SetScope(scope).SetStandardRateSnapshot(standardRateSnapshot).
			SetStandardUnitSnapshot(standardUnitSnapshot).SetMinutesCredited(minutesCredited).
			SetMinutesRemaining(minutesRemaining).SetRealCents(realCents).
			SetRealCentsRemaining(realCentsRemaining).SetRefundedCents(refundedCents).
			SetRefundStatus(refundStatus).SetQrCodeURL(qrCodeURL)
		if tenantID.Valid {
			b.SetTenantID(tenantID.String)
		}
		if planSetID.Valid {
			b.SetPlanSetID(planSetID.String)
		}
		if planID.Valid {
			b.SetPlanID(planID.String)
		}
		if createdAt.Valid {
			b.SetCreatedAt(createdAt.Time)
		}
		if paidAt.Valid {
			b.SetPaidAt(paidAt.Time)
		}
		if expiresAt.Valid {
			b.SetExpiresAt(expiresAt.Time)
		}
		if _, err := b.Save(ctx); err != nil {
			return migrated, total, err
		}
		migrated++
	}
	return migrated, total, rows.Err()
}

func migrateBalanceLogs(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, user_id, type, scope, tenant_id, balance_type, amount_cents,
		balance_before_cents, balance_after_cents, delta_minutes, balance_before, balance_after,
		order_id, admin_id, remark, created_at FROM balance_logs`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, userID, logType, scope, balanceType, remark string
		var amountCents, balanceBeforeCents, balanceAfterCents, deltaMinutes int
		var tenantID, orderID, adminID sql.NullString
		var balanceBefore, balanceAfter, createdAt sql.NullTime
		if err := rows.Scan(&id, &userID, &logType, &scope, &tenantID, &balanceType, &amountCents,
			&balanceBeforeCents, &balanceAfterCents, &deltaMinutes, &balanceBefore, &balanceAfter,
			&orderID, &adminID, &remark, &createdAt); err != nil {
			return migrated, total, err
		}

		b := client.BalanceLog.Create().SetID(id).SetUserID(userID).SetType(logType).SetScope(scope).
			SetBalanceType(balanceType).SetAmountCents(amountCents).SetBalanceBeforeCents(balanceBeforeCents).
			SetBalanceAfterCents(balanceAfterCents).SetDeltaMinutes(deltaMinutes).SetRemark(remark)
		if tenantID.Valid {
			b.SetTenantID(tenantID.String)
		}
		if orderID.Valid {
			b.SetOrderID(orderID.String)
		}
		if adminID.Valid {
			b.SetAdminID(adminID.String)
		}
		if balanceBefore.Valid {
			b.SetBalanceBefore(balanceBefore.Time)
		}
		if balanceAfter.Valid {
			b.SetBalanceAfter(balanceAfter.Time)
		}
		if createdAt.Valid {
			b.SetCreatedAt(createdAt.Time)
		}
		if _, err := b.Save(ctx); err != nil {
			return migrated, total, err
		}
		migrated++
	}
	return migrated, total, rows.Err()
}

func migrateUserTenantBalances(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, user_id, tenant_id, balance_minutes, created_at, updated_at FROM user_tenant_balances`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, userID, tenantID string
		var balanceMinutes int
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &userID, &tenantID, &balanceMinutes, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.UserTenantBalance.Create().SetID(id).SetUserID(userID).SetTenantID(tenantID).
			SetBalanceMinutes(balanceMinutes)
		if createdAt.Valid {
			b.SetCreatedAt(createdAt.Time)
		}
		if updatedAt.Valid {
			b.SetUpdatedAt(updatedAt.Time)
		}
		if _, err := b.Save(ctx); err != nil {
			return migrated, total, err
		}
		migrated++
	}
	return migrated, total, rows.Err()
}
