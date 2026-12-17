package main

import (
	"context"
	"database/sql"

	"appdeck/ent"
)

func migrateUsers(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, openid, unionid, nickname, avatar_url, auth_level,
		balance_cents, bonus_balance_cents, balance_expiry, total_recharge_amount, status,
		created_at, updated_at, last_login_at FROM users`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, openid, unionid, nickname, avatarURL, authLevel string
		var balanceCents, bonusBalanceCents, totalRechargeAmount, status int
		var balanceExpiry, lastLoginAt sql.NullTime
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &openid, &unionid, &nickname, &avatarURL, &authLevel,
			&balanceCents, &bonusBalanceCents, &balanceExpiry, &totalRechargeAmount, &status,
			&createdAt, &updatedAt, &lastLoginAt); err != nil {
			return migrated, total, err
		}

		b := client.User.Create().
			SetID(id).SetOpenid(openid).SetUnionid(unionid).SetNickname(nickname).
			SetAvatarURL(avatarURL).SetAuthLevel(authLevel).SetBalanceCents(balanceCents).
			SetBonusBalanceCents(bonusBalanceCents).SetTotalRechargeAmount(totalRechargeAmount).
			SetStatus(status)
		if balanceExpiry.Valid {
			b.SetBalanceExpiry(balanceExpiry.Time)
		}
		if lastLoginAt.Valid {
			b.SetLastLoginAt(lastLoginAt.Time)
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

func migrateCategories(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, name, order_num, created_at, updated_at FROM categories`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, name string
		var orderNum int
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &name, &orderNum, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.Category.Create().SetID(id).SetName(name).SetOrderNum(orderNum)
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

func migrateApps(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, name, description, icon_url, big_pic_url, launch_param,
		launch_type, retroarch_core, retroarch_rom, title_id, order_num, click_count,
		created_at, updated_at, deleted_at FROM apps`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, name, description, iconURL, bigPicURL, launchParam, launchType string
		var retroarchCore, retroarchRom, titleID string
		var orderNum, clickCount int
		var createdAt, updatedAt, deletedAt sql.NullTime
		if err := rows.Scan(&id, &name, &description, &iconURL, &bigPicURL, &launchParam,
			&launchType, &retroarchCore, &retroarchRom, &titleID, &orderNum, &clickCount,
			&createdAt, &updatedAt, &deletedAt); err != nil {
			return migrated, total, err
		}
		b := client.App.Create().SetID(id).SetName(name).SetDescription(description).
			SetIconURL(iconURL).SetBigPicURL(bigPicURL).SetLaunchParam(launchParam).
			SetLaunchType(launchType).SetRetroarchCore(retroarchCore).SetRetroarchRom(retroarchRom).
			SetTitleID(titleID).SetOrderNum(orderNum).SetClickCount(clickCount)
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

func migrateAdmins(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, username, password, display_name, status, created_at, updated_at FROM admins`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, username, password, displayName string
		var status int
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &username, &password, &displayName, &status, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.Admin.Create().SetID(id).SetUsername(username).SetPassword(password).
			SetDisplayName(displayName).SetStatus(status)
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

func migrateMoonlightHosts(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, host, port, enabled, paired, sunshine_user, sunshine_pass,
		occupied_by_device_id, occupied_at, created_at, updated_at FROM moonlight_hosts`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, host, sunshineUser, sunshinePass string
		var port int
		var enabled, paired bool
		var occupiedByDeviceID sql.NullString
		var occupiedAt, createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &host, &port, &enabled, &paired, &sunshineUser, &sunshinePass,
			&occupiedByDeviceID, &occupiedAt, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.MoonlightHost.Create().SetID(id).SetHost(host).SetPort(port).
			SetEnabled(enabled).SetPaired(paired).SetSunshineUser(sunshineUser).SetSunshinePass(sunshinePass)
		if occupiedByDeviceID.Valid {
			b.SetOccupiedByDeviceID(occupiedByDeviceID.String)
		}
		if occupiedAt.Valid {
			b.SetOccupiedAt(occupiedAt.Time)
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

func migrateSettings(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, "SELECT id, `key`, value, created_at, updated_at FROM settings")
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, key, value string
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&id, &key, &value, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.Setting.Create().SetID(id).SetKey(key).SetValue(value)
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

func migrateSystemConfig(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, "SELECT `key`, value, description, created_at, updated_at FROM system_config")
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var key, value, description string
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&key, &value, &description, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		// No custom id field -- Postgres assigns its own serial id.
		b := client.SystemConfig.Create().SetKey(key).SetValue(value).SetDescription(description)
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

func migrateVersion(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, "SELECT version, updated_at FROM version")
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var version string
		var updatedAt sql.NullTime
		if err := rows.Scan(&version, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.Version.Create().SetVersion(version)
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

func migrateScreensaverVideos(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, filename, original_name, content_type, size, hash, created_at FROM screensaver_videos`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, filename, originalName, contentType, hash string
		var size int64
		var createdAt sql.NullTime
		if err := rows.Scan(&id, &filename, &originalName, &contentType, &size, &hash, &createdAt); err != nil {
			return migrated, total, err
		}
		b := client.ScreensaverVideo.Create().SetID(id).SetFilename(filename).
			SetOriginalName(originalName).SetContentType(contentType).SetSize(size).SetHash(hash)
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

func migrateSaveStorageConfig(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT enabled, storage_type, local_path, s3_bucket, s3_region, s3_prefix,
		created_at, updated_at FROM save_storage_config`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var enabled bool
		var storageType, localPath, s3Bucket, s3Region, s3Prefix string
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&enabled, &storageType, &localPath, &s3Bucket, &s3Region, &s3Prefix, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.SaveStorageConfig.Create().SetEnabled(enabled).SetStorageType(storageType).
			SetLocalPath(localPath).SetS3Bucket(s3Bucket).SetS3Region(s3Region).SetS3Prefix(s3Prefix)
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

func migrateBackupSchedules(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT enabled, interval_hours, max_backups, last_backup_at, created_at, updated_at FROM backup_schedules`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var enabled bool
		var intervalHours, maxBackups int
		var lastBackupAt, createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&enabled, &intervalHours, &maxBackups, &lastBackupAt, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.BackupSchedule.Create().SetEnabled(enabled).SetIntervalHours(intervalHours).SetMaxBackups(maxBackups)
		if lastBackupAt.Valid {
			b.SetLastBackupAt(lastBackupAt.Time)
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

func migrateGlobalRechargePackages(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT id, name, price_cents, real_cents, bonus_cents, sort_order, status,
		created_at, updated_at, deleted_at FROM global_recharge_packages`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var id, name string
		var priceCents, realCents, bonusCents, sortOrder, status int
		var createdAt, updatedAt, deletedAt sql.NullTime
		if err := rows.Scan(&id, &name, &priceCents, &realCents, &bonusCents, &sortOrder, &status,
			&createdAt, &updatedAt, &deletedAt); err != nil {
			return migrated, total, err
		}
		b := client.GlobalRechargePackage.Create().SetID(id).SetName(name).SetPriceCents(priceCents).
			SetRealCents(realCents).SetBonusCents(bonusCents).SetSortOrder(sortOrder).SetStatus(status)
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

func migrateUserSaveData(ctx context.Context, mdb *sql.DB, client *ent.Client) (int, int, error) {
	rows, err := mdb.QueryContext(ctx, `SELECT user_id, storage_key, size_bytes, checksum, created_at, updated_at FROM user_save_data`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	total, migrated := 0, 0
	for rows.Next() {
		total++
		var userID, storageKey, checksum string
		var sizeBytes int64
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&userID, &storageKey, &sizeBytes, &checksum, &createdAt, &updatedAt); err != nil {
			return migrated, total, err
		}
		b := client.UserSaveData.Create().SetUserID(userID).SetStorageKey(storageKey).
			SetSizeBytes(sizeBytes).SetChecksum(checksum)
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
