package services

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"appdeck/database"
	"appdeck/ent"
)

type VersionService struct{}

func NewVersionService() *VersionService {
	return &VersionService{}
}

// GetCurrentVersion 获取当前数据版本
func (s *VersionService) GetCurrentVersion() (*ent.Version, error) {
	return database.DB.Version.Query().First(context.Background())
}

// IncrementVersion 版本号自增 (格式: YYMM.DD.x)
// 例如: 2512.03.1 表示 2025年12月03日的第1个版本
func (s *VersionService) IncrementVersion() error {
	return s.incrementVersion(context.Background(), database.DB.Version)
}

// IncrementVersionTx is IncrementVersion run against an open transaction.
func (s *VersionService) IncrementVersionTx(ctx context.Context, tx *ent.Tx) error {
	return s.incrementVersion(ctx, tx.Version)
}

func (s *VersionService) incrementVersion(ctx context.Context, client *ent.VersionClient) error {
	now := time.Now()
	newVersionPrefix := fmt.Sprintf("%02d%02d.%02d",
		now.Year()%100, // YY: 2025 -> 25
		now.Month(),    // MM: 12
		now.Day())      // DD: 03

	currentVersion, err := client.Query().First(ctx)
	if err != nil {
		// 如果记录不存在，创建新的
		_, err := client.Create().SetVersion(newVersionPrefix + ".1").Save(ctx)
		return err
	}

	// 解析当前版本
	parts := strings.Split(currentVersion.Version, ".")
	if len(parts) != 3 {
		// 格式错误，重置为新格式
		_, err := currentVersion.Update().SetVersion(newVersionPrefix + ".1").Save(ctx)
		return err
	}

	currentDatePart := parts[0] + "." + parts[1] // YYMM.DD
	newDatePart := newVersionPrefix              // YYMM.DD

	var newVersion string
	if currentDatePart == newDatePart {
		// 同一天，自增计数器
		counter, err := strconv.Atoi(parts[2])
		if err != nil {
			counter = 0
		}
		newVersion = fmt.Sprintf("%s.%d", newDatePart, counter+1)
	} else {
		// 新的一天，重置计数器为 1
		newVersion = newDatePart + ".1"
	}

	_, err = currentVersion.Update().SetVersion(newVersion).Save(ctx)
	return err
}
