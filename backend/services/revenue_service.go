package services

import (
	"context"
	"time"

	"appdeck/database"
)

// RevenueService 收入服务
type RevenueService struct{}

// NewRevenueService 创建收入服务实例
func NewRevenueService() *RevenueService {
	return &RevenueService{}
}

// RevenueSummaryParams 收入汇总查询参数
type RevenueSummaryParams struct {
	Period   string    // daily|weekly|monthly
	DateFrom time.Time // 开始日期（包含）
	DateTo   time.Time // 结束日期（包含）
	Page     int       // 当前页码（从1开始）
	Limit    int       // 每页数量
}

// BreakdownItem 收入分解数据项
type BreakdownItem struct {
	PeriodStart     string `json:"period_start"`     // ISO 8601
	PeriodEnd       string `json:"period_end"`       // ISO 8601
	RevenueCents    int    `json:"revenue_cents"`    // 实际收入（分）
	SessionCount    int    `json:"session_count"`    // 完成会话数
	DurationMinutes int    `json:"duration_minutes"` // 总会话时长（分钟）
	UserCount       int    `json:"user_count"`       // 活跃用户数
}

// BreakdownPagination 分解数据分页响应
type BreakdownPagination struct {
	Items []BreakdownItem `json:"items"`
	Total int             `json:"total"`
	Page  int             `json:"page"`
	Limit int             `json:"limit"`
}

// RevenueSummary 收入汇总响应
type RevenueSummary struct {
	TotalRevenueCents    int                 `json:"total_revenue_cents"`
	TotalSessions        int                 `json:"total_sessions"`
	TotalDurationMinutes int                 `json:"total_duration_minutes"`
	ActiveUsersCount     int                 `json:"active_users_count"`
	GlobalPackageSales   int                 `json:"global_package_sales"`
	TenantPackageSales   int                 `json:"tenant_package_sales"`
	TotalRefunds         int                 `json:"total_refunds"`
	TotalBonusIssued     int                 `json:"total_bonus_issued"`
	Breakdown            BreakdownPagination `json:"breakdown"`
}

// GetRevenueSummary 获取收入汇总数据
//
// These are ad-hoc aggregate (SUM/COUNT DISTINCT) reporting queries that
// don't fit ent's query builder well, so they go straight through the raw
// *sql.DB behind the ent client (database.SQLDB) instead.
func (s *RevenueService) GetRevenueSummary(params RevenueSummaryParams) (*RevenueSummary, error) {
	ctx := context.Background()
	db := database.SQLDB

	var totalRevenueCents, totalSessions, totalDurationSec, activeUsersCount int64

	if err := db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(total_cost), 0), COUNT(*), COALESCE(SUM(duration_sec), 0), COUNT(DISTINCT user_id)
		 FROM billing_sessions WHERE ended_at IS NOT NULL AND started_at >= $1 AND started_at <= $2`,
		params.DateFrom, params.DateTo,
	).Scan(&totalRevenueCents, &totalSessions, &totalDurationSec, &activeUsersCount); err != nil {
		return nil, err
	}

	// Query recharge order stats
	var globalPackageSales, tenantPackageSales, totalRefunds, totalBonusIssued int64

	if err := db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(amount_cents), 0) FROM recharge_orders WHERE scope = $1 AND status = $2`,
		"global", 1,
	).Scan(&globalPackageSales); err != nil {
		return nil, err
	}

	if err := db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(amount_cents), 0) FROM recharge_orders WHERE scope = $1 AND status = $2`,
		"tenant", 1,
	).Scan(&tenantPackageSales); err != nil {
		return nil, err
	}

	if err := db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(refunded_cents), 0) FROM recharge_orders WHERE status IN (1, 3)`,
	).Scan(&totalRefunds); err != nil {
		return nil, err
	}

	if err := db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(bonus_cents), 0) FROM recharge_orders WHERE scope = $1 AND status = $2`,
		"global", 1,
	).Scan(&totalBonusIssued); err != nil {
		return nil, err
	}

	// 生成分解数据
	breakdown, err := s.generateBreakdown(params)
	if err != nil {
		return nil, err
	}

	return &RevenueSummary{
		TotalRevenueCents:    int(totalRevenueCents),
		TotalSessions:        int(totalSessions),
		TotalDurationMinutes: int(totalDurationSec / 60),
		ActiveUsersCount:     int(activeUsersCount),
		GlobalPackageSales:   int(globalPackageSales),
		TenantPackageSales:   int(tenantPackageSales),
		TotalRefunds:         int(totalRefunds),
		TotalBonusIssued:     int(totalBonusIssued),
		Breakdown:            breakdown,
	}, nil
}

// generateBreakdown 生成按时间段分解的数据（分页）
func (s *RevenueService) generateBreakdown(params RevenueSummaryParams) (BreakdownPagination, error) {
	ctx := context.Background()
	db := database.SQLDB

	// 计算所有日期段（降序，最新的在前）
	periods := s.calculatePeriods(params)
	totalPeriods := len(periods)

	// 计算分页范围
	startIdx := (params.Page - 1) * params.Limit
	endIdx := startIdx + params.Limit

	// 边界检查
	if startIdx >= totalPeriods {
		// 超出范围，返回空结果
		return BreakdownPagination{
			Items: []BreakdownItem{},
			Total: totalPeriods,
			Page:  params.Page,
			Limit: params.Limit,
		}, nil
	}

	if endIdx > totalPeriods {
		endIdx = totalPeriods
	}

	// 只查询当前页的时间段
	pagePeriods := periods[startIdx:endIdx]
	var results []BreakdownItem

	for _, period := range pagePeriods {
		var revenueCents, sessionCount, durationSec, userCount int64

		if err := db.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(total_cost), 0), COUNT(*), COALESCE(SUM(duration_sec), 0), COUNT(DISTINCT user_id)
			 FROM billing_sessions WHERE ended_at IS NOT NULL AND started_at >= $1 AND started_at < $2`,
			period.Start, period.End,
		).Scan(&revenueCents, &sessionCount, &durationSec, &userCount); err != nil {
			return BreakdownPagination{}, err
		}

		results = append(results, BreakdownItem{
			PeriodStart:     period.Start.Format(time.RFC3339),
			PeriodEnd:       period.End.Format(time.RFC3339),
			RevenueCents:    int(revenueCents),
			SessionCount:    int(sessionCount),
			DurationMinutes: int(durationSec / 60),
			UserCount:       int(userCount),
		})
	}

	return BreakdownPagination{
		Items: results,
		Total: totalPeriods,
		Page:  params.Page,
		Limit: params.Limit,
	}, nil
}

// Period 时间段
type Period struct {
	Start time.Time
	End   time.Time
}

// calculatePeriods 计算时间段列表（降序：最新的在前）
func (s *RevenueService) calculatePeriods(params RevenueSummaryParams) []Period {
	// First generate periods in ASC order, then reverse for DESC
	var periods []Period

	dateFromNormalized := time.Date(params.DateFrom.Year(), params.DateFrom.Month(), params.DateFrom.Day(), 0, 0, 0, 0, params.DateFrom.Location())
	dateToNormalized := time.Date(params.DateTo.Year(), params.DateTo.Month(), params.DateTo.Day(), 23, 59, 59, 999999999, params.DateTo.Location())

	current := dateFromNormalized

	for current.Before(dateToNormalized) {
		var periodEnd time.Time

		switch params.Period {
		case "daily":
			periodEnd = current.AddDate(0, 0, 1)
		case "weekly":
			periodEnd = current.AddDate(0, 0, 7)
		case "monthly":
			year, month, _ := current.Date()
			firstOfMonth := time.Date(year, month, 1, 0, 0, 0, 0, current.Location())
			periodEnd = firstOfMonth.AddDate(0, 1, 0)
		default:
			periodEnd = current.AddDate(0, 0, 1)
		}

		// Don't exceed date range
		if periodEnd.After(dateToNormalized.AddDate(0, 0, 1)) {
			periodEnd = time.Date(dateToNormalized.Year(), dateToNormalized.Month(), dateToNormalized.Day()+1, 0, 0, 0, 0, dateToNormalized.Location())
		}

		periods = append(periods, Period{
			Start: current,
			End:   periodEnd,
		})

		current = periodEnd

		if len(periods) > 10000 {
			break
		}
	}

	// Reverse for DESC order (newest first)
	for i, j := 0, len(periods)-1; i < j; i, j = i+1, j-1 {
		periods[i], periods[j] = periods[j], periods[i]
	}

	return periods
}
