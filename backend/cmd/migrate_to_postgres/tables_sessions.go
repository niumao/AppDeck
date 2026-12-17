package main

import (
	"context"
	"database/sql"

	"appdeck/ent"
)

func migrateBillingSessions(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, user_id, client_id, app_id, plan_id, tenant_id, plan_set_id,
		tenant_minutes_consumed, global_real_cents_consumed, global_bonus_cents_consumed, started_at,
		ended_at, duration_sec, total_cost, last_billed_cost, created_at, updated_at FROM billing_sessions`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, userID, clientID, planID, tenantID, planSetID string
		var tenantMinutesConsumed, globalRealCentsConsumed, globalBonusCentsConsumed int
		var durationSec, totalCost, lastBilledCost int
		var appID sql.NullString
		var startedAt, createdAt, updatedAt sql.NullTime
		var endedAt sql.NullTime
		if err := rows.Scan(&id, &userID, &clientID, &appID, &planID, &tenantID, &planSetID,
			&tenantMinutesConsumed, &globalRealCentsConsumed, &globalBonusCentsConsumed, &startedAt,
			&endedAt, &durationSec, &totalCost, &lastBilledCost, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}

		b := client.BillingSession.Create().SetID(id).SetUserID(userID).SetClientID(clientID).
			SetPlanID(planID).SetTenantID(tenantID).SetPlanSetID(planSetID).
			SetTenantMinutesConsumed(tenantMinutesConsumed).
			SetGlobalRealCentsConsumed(globalRealCentsConsumed).
			SetGlobalBonusCentsConsumed(globalBonusCentsConsumed).
			SetDurationSec(durationSec).SetTotalCost(totalCost).SetLastBilledCost(lastBilledCost)
		if appID.Valid {
			b.SetAppID(appID.String)
		}
		if startedAt.Valid {
			b.SetStartedAt(startedAt.Time)
		}
		if endedAt.Valid {
			b.SetEndedAt(endedAt.Time)
		}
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

func migrateBillingSessionSegments(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, session_id, balance_source, rate_snapshot, rate_unit_snapshot,
		started_at, ended_at, duration_sec, minutes_consumed, real_cents_consumed, bonus_cents_consumed,
		created_at FROM billing_session_segments`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, sessionID, balanceSource, rateUnitSnapshot string
		var rateSnapshot, durationSec, minutesConsumed, realCentsConsumed, bonusCentsConsumed int
		var startedAt, createdAt sql.NullTime
		var endedAt sql.NullTime
		if err := rows.Scan(&id, &sessionID, &balanceSource, &rateSnapshot, &rateUnitSnapshot,
			&startedAt, &endedAt, &durationSec, &minutesConsumed, &realCentsConsumed, &bonusCentsConsumed,
			&createdAt); err != nil {
			return migrated, total, err
		}

		b := client.BillingSessionSegment.Create().SetID(id).SetSessionID(sessionID).
			SetBalanceSource(balanceSource).SetRateSnapshot(rateSnapshot).SetRateUnitSnapshot(rateUnitSnapshot).
			SetDurationSec(durationSec).SetMinutesConsumed(minutesConsumed).
			SetRealCentsConsumed(realCentsConsumed).SetBonusCentsConsumed(bonusCentsConsumed)
		if startedAt.Valid {
			b.SetStartedAt(startedAt.Time)
		}
		if endedAt.Valid {
			b.SetEndedAt(endedAt.Time)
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

func migrateSessionAppLogs(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, session_id, app_id, app_name, launched_at, quit_at,
		quit_reason, duration_sec, created_at, updated_at FROM session_app_logs`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, sessionID, appID, appName, quitReason string
		var durationSec int
		var launchedAt, createdAt, updatedAt sql.NullTime
		var quitAt sql.NullTime
		if err := rows.Scan(&id, &sessionID, &appID, &appName, &launchedAt, &quitAt, &quitReason,
			&durationSec, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}

		b := client.SessionAppLog.Create().SetID(id).SetSessionID(sessionID).SetAppID(appID).
			SetAppName(appName).SetQuitReason(quitReason).SetDurationSec(durationSec)
		if launchedAt.Valid {
			b.SetLaunchedAt(launchedAt.Time)
		}
		if quitAt.Valid {
			b.SetQuitAt(quitAt.Time)
		}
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

func migrateAppCategories(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT app_id, category_id FROM app_categories`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	byApp := map[string][]string{}
	total := 0
	for rows.Next() {
		total++
		var appID, categoryID string
		if err := rows.Scan(&appID, &categoryID); err != nil {
			return 0, total, err
		}
		byApp[appID] = append(byApp[appID], categoryID)
	}
	if err := rows.Err(); err != nil {
		return 0, total, err
	}

	migrated := 0
	for appID, categoryIDs := range byApp {
		if _, err := client.App.UpdateOneID(appID).AddCategoryIDs(categoryIDs...).Save(ctx); err != nil {
			return migrated, total, err
		}
		migrated += len(categoryIDs)
	}
	return migrated, total, nil
}
