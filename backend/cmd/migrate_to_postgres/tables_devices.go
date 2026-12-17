package main

import (
	"context"
	"database/sql"

	"appdeck/ent"
)

func migrateRegisteredDevices(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, machine_code, host_id, device_name, status, ip, remark,
		shutdown_enabled, shutdown_time, poweron_enabled, poweron_time, bypass_charge_enabled,
		tenant_id, last_attempt_at, created_at, updated_at FROM registered_devices`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, machineCode, hostID, deviceName, status, ip, remark string
		var shutdownEnabled, poweronEnabled, bypassChargeEnabled bool
		var shutdownTime, poweronTime string
		var tenantID sql.NullString
		var lastAttemptAt, createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &machineCode, &hostID, &deviceName, &status, &ip, &remark,
			&shutdownEnabled, &shutdownTime, &poweronEnabled, &poweronTime, &bypassChargeEnabled,
			&tenantID, &lastAttemptAt, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}

		b := client.RegisteredDevice.Create().SetID(id).SetMachineCode(machineCode).SetHostID(hostID).
			SetDeviceName(deviceName).SetStatus(status).SetIP(ip).SetRemark(remark).
			SetShutdownEnabled(shutdownEnabled).SetShutdownTime(shutdownTime).
			SetPoweronEnabled(poweronEnabled).SetPoweronTime(poweronTime).
			SetBypassChargeEnabled(bypassChargeEnabled)
		if tenantID.Valid {
			b.SetTenantID(tenantID.String)
		}
		if lastAttemptAt.Valid {
			b.SetLastAttemptAt(lastAttemptAt.Time)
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

func migrateDeviceClients(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, user_id, name, machine_id, host_id, machine_code, device_id,
		plan_id, steam_id, last_active_at, status, created_at, updated_at FROM user_clients`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, userID, name, machineID, hostID, machineCode, deviceID, steamID string
		var status int
		var planID sql.NullString
		var lastActiveAt, createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &userID, &name, &machineID, &hostID, &machineCode, &deviceID,
			&planID, &steamID, &lastActiveAt, &status, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}

		b := client.DeviceClient.Create().SetID(id).SetUserID(userID).SetName(name).
			SetMachineID(machineID).SetHostID(hostID).SetMachineCode(machineCode).
			SetDeviceID(deviceID).SetSteamID(steamID).SetStatus(status)
		if planID.Valid {
			b.SetPlanID(planID.String)
		}
		if lastActiveAt.Valid {
			b.SetLastActiveAt(lastActiveAt.Time)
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

func migrateTenantScreensavers(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, tenant_id, video_id, start_date, end_date, start_time,
		end_time, created_at, updated_at FROM tenant_screensavers`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, tenantID, videoID, startDate, endDate, startTime, endTime string
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &tenantID, &videoID, &startDate, &endDate, &startTime, &endTime,
			&createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.TenantScreensaver.Create().SetID(id).SetTenantID(tenantID).SetVideoID(videoID).
			SetStartDate(startDate).SetEndDate(endDate).SetStartTime(startTime).SetEndTime(endTime)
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

func migrateTenantAppClicks(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, tenant_id, app_id, click_count, created_at, updated_at FROM tenant_app_clicks`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, tenantID, appID string
		var clickCount int
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &tenantID, &appID, &clickCount, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.TenantAppClick.Create().SetID(id).SetTenantID(tenantID).SetAppID(appID).SetClickCount(clickCount)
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

func migrateAdminNotebooks(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT user_id, content, updated_at FROM admin_notebooks`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var userID, content string
		var updatedAt sql.NullTime
		if err := rows.Scan(&userID, &content, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.AdminNotebook.Create().SetID(userID).SetContent(content)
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

func migrateLoginSessions(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, scene_str, user_id, token, status, created_at, expires_at FROM login_sessions`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, sceneStr, token string
		var status int
		var userID sql.NullString
		var createdAt, expiresAt sql.NullTime
		if err := rows.Scan(&id, &sceneStr, &userID, &token, &status, &createdAt, &expiresAt); err != nil {
			return migrated, total, err
		}
		b := client.LoginSession.Create().SetID(id).SetSceneStr(sceneStr).SetToken(token).SetStatus(status)
		if userID.Valid {
			b.SetUserID(userID.String)
		}
		if createdAt.Valid {
			b.SetCreatedAt(createdAt.Time)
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

func migrateShellLogs(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, machine_code, command, stdout, stderr, exit_code, status,
		duration_ms, executed_by, created_at, updated_at FROM shell_logs`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, machineCode, command, stdout, stderr, status, executedBy string
		var exitCode, durationMs int
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &machineCode, &command, &stdout, &stderr, &exitCode, &status,
			&durationMs, &executedBy, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.ShellLog.Create().SetID(id).SetMachineCode(machineCode).SetCommand(command).
			SetStdout(stdout).SetStderr(stderr).SetExitCode(exitCode).SetStatus(status).
			SetDurationMs(durationMs).SetExecutedBy(executedBy)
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
