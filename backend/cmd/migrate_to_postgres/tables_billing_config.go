package main

import (
	"context"
	"database/sql"

	"appdeck/ent"
)

// planSetFKs stashes the standard_plan_id/global_rate_plan_id each plan_set
// needs, to be applied in pass 2 once billing_plans exist.
var planSetFKs = map[string][2]*string{}

func migratePlanSetsPass1(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, name, description, is_default, standard_plan_id,
		global_rate_plan_id, status, created_at, updated_at, deleted_at FROM plan_sets`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, name, description string
		var isDefault, status int
		var standardPlanID, globalRatePlanID sql.NullString
		var createdAt, updatedAt, deletedAt sql.NullTime
		if err := rows.Scan(&id, &name, &description, &isDefault, &standardPlanID, &globalRatePlanID,
			&status, &createdAt, &updatedAt, &deletedAt); err != nil {
			return migrated, total, err
		}

		var std, global *string
		if standardPlanID.Valid {
			v := standardPlanID.String
			std = &v
		}
		if globalRatePlanID.Valid {
			v := globalRatePlanID.String
			global = &v
		}
		planSetFKs[id] = [2]*string{std, global}

		b := client.PlanSet.Create().SetID(id).SetName(name).SetDescription(description).
			SetIsDefault(isDefault).SetStatus(status)
		if createdAt.Valid {
			b.SetCreatedAt(createdAt.Time)
		}
		if updatedAt.Valid {
			b.SetUpdatedAt(updatedAt.Time)
		}
		if deletedAt.Valid {
			b.SetDeletedAt(deletedAt.Time)
		}
		if _, err := b.Save(ctx); err != nil {
			return migrated, total, err
		}
		migrated++
	}
	return migrated, total, rows.Err()
}

func migratePlanSetsPass2(ctx context.Context, _ *sql.DB, client *ent.Client) (int, int, error) {
	total, migrated := len(planSetFKs), 0
	for id, fks := range planSetFKs {
		b := client.PlanSet.UpdateOneID(id)
		if fks[0] != nil {
			b.SetStandardPlanID(*fks[0])
		}
		if fks[1] != nil {
			b.SetGlobalRatePlanID(*fks[1])
		}
		if _, err := b.Save(ctx); err != nil {
			return migrated, total, err
		}
		migrated++
	}
	return migrated, total, nil
}

// tenantPlanSetFKs stashes each tenant's plan_set_id for pass 2.
var tenantPlanSetFKs = map[string]*string{}

func migrateTenantsPass1(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, username, password, display_name, phone, status,
		plan_set_id, global_enabled, free_play, created_at, updated_at FROM tenants`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, username, password, displayName, phone string
		var status, globalEnabled, freePlay int
		var planSetID sql.NullString
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &username, &password, &displayName, &phone, &status,
			&planSetID, &globalEnabled, &freePlay, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}

		if planSetID.Valid {
			v := planSetID.String
			tenantPlanSetFKs[id] = &v
		}

		b := client.Tenant.Create().SetID(id).SetUsername(username).SetPassword(password).
			SetDisplayName(displayName).SetPhone(phone).SetStatus(status).
			SetGlobalEnabled(globalEnabled).SetFreePlay(freePlay)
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

func migrateTenantsPass2(ctx context.Context, _ *sql.DB, client *ent.Client) (int, int, error) {
	total, migrated := len(tenantPlanSetFKs), 0
	for id, planSetID := range tenantPlanSetFKs {
		if _, err := client.Tenant.UpdateOneID(id).SetPlanSetID(*planSetID).Save(ctx); err != nil {
			return migrated, total, err
		}
		migrated++
	}
	return migrated, total, nil
}

func migrateBillingPlans(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, name, rate, unit, plan_set_id, type, price_cents,
		gives_minutes, description, is_default, status, created_at, updated_at FROM billing_plans`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, name, unit, planType, description string
		var rate, priceCents, givesMinutes, isDefault, status int
		var planSetID sql.NullString
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &name, &rate, &unit, &planSetID, &planType, &priceCents,
			&givesMinutes, &description, &isDefault, &status, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}

		b := client.BillingPlan.Create().SetID(id).SetName(name).SetRate(rate).SetUnit(unit).
			SetType(planType).SetPriceCents(priceCents).SetGivesMinutes(givesMinutes).
			SetDescription(description).SetIsDefault(isDefault).SetStatus(status)
		if planSetID.Valid {
			b.SetPlanSetID(planSetID.String)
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
