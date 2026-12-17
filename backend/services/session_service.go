package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/app"
	"appdeck/ent/billingsession"
	"appdeck/ent/billingsessionsegment"
	"appdeck/ent/deviceclient"
	"appdeck/ent/planset"
	"appdeck/ent/rechargeorder"
	"appdeck/ent/registereddevice"
	"appdeck/ent/sessionapplog"
	"appdeck/ent/user"
	"appdeck/logger"
	"appdeck/models"
)

type SessionService struct{}

func NewSessionService() *SessionService {
	return &SessionService{}
}

func (s *SessionService) GetActiveSessions() ([]*ent.BillingSession, error) {
	return database.DB.BillingSession.Query().
		Where(billingsession.EndedAtIsNil()).
		WithUser().
		WithClient().
		WithApp().
		WithPlan().
		Order(ent.Desc(billingsession.FieldStartedAt)).
		All(context.Background())
}

func (s *SessionService) GetSessionByID(id string) (*ent.BillingSession, error) {
	return database.DB.BillingSession.Query().
		Where(billingsession.ID(id)).
		WithUser().
		WithClient().
		WithApp().
		WithPlan().
		Only(context.Background())
}

func (s *SessionService) CreateSession(userID, clientID string, appID *string, planID string) (string, error) {
	ctx := context.Background()
	builder := database.DB.BillingSession.Create().
		SetUserID(userID).
		SetClientID(clientID).
		SetPlanID(planID).
		SetStartedAt(time.Now())
	if appID != nil {
		builder = builder.SetAppID(*appID)
	}

	session, err := builder.Save(ctx)
	if err != nil {
		return "", err
	}

	return session.ID, nil
}

func (s *SessionService) EndSession(id string) error {
	ctx := context.Background()
	session, err := database.DB.BillingSession.Get(ctx, id)
	if err != nil {
		return err
	}

	if session.EndedAt != nil {
		return errors.New("会话已结束")
	}

	now := time.Now()
	durationSec := int(now.Sub(session.StartedAt).Seconds())

	plan, err := database.DB.BillingPlan.Get(ctx, session.PlanID)
	if err != nil {
		return err
	}

	totalCost := s.calculateCost(plan, durationSec)

	_, err = session.Update().
		SetEndedAt(now).
		SetDurationSec(durationSec).
		SetTotalCost(totalCost).
		Save(ctx)
	return err
}

// SessionStartResult represents the result of starting a session
type SessionStartResult struct {
	ID                   string   `json:"id"`
	PlanID               string   `json:"plan_id"`
	PlanRateCents        int      `json:"plan_rate_cents"`
	PlanUnit             string   `json:"plan_unit"`
	BalanceCents         int      `json:"balance_cents"`
	RemainingSeconds     int      `json:"remaining_seconds"`
	BalanceSource        string   `json:"balance_source"`
	TenantBalanceMinutes int      `json:"tenant_balance_minutes"`
	GlobalBalanceCents   int      `json:"global_balance_cents"`
	OtherSessionCount    int      `json:"other_session_count"`
	OtherDeviceNames     []string `json:"other_device_names"`
}

// SessionHeartbeatResult represents the result of a session heartbeat
type SessionHeartbeatResult struct {
	BalanceCents         int    `json:"balance_cents"`
	RemainingSeconds     int    `json:"remaining_seconds"`
	DurationSeconds      int    `json:"duration_seconds"`
	CostCents            int    `json:"cost_cents"`
	BalanceSource        string `json:"balance_source"`
	TenantBalanceMinutes int    `json:"tenant_balance_minutes"`
	GlobalBalanceCents   int    `json:"global_balance_cents"`
}

// StartSessionOnBind starts a billing session when device is bound (no specific app)
func (s *SessionService) StartSessionOnBind(userID, clientID string) (*SessionStartResult, error) {
	return s.startSessionInternal(userID, clientID, nil)
}

// startSessionInternal is the internal implementation with nullable appID
func (s *SessionService) startSessionInternal(userID, clientID string, appID *string) (*SessionStartResult, error) {
	ctx := context.Background()

	// 1. Get user
	u, err := database.DB.User.Get(ctx, userID)
	if err != nil {
		return nil, errors.New("用户不存在")
	}

	// 2. Get DeviceClient by clientID to get machine_code
	client, err := database.DB.DeviceClient.Get(ctx, clientID)
	if err != nil {
		return nil, errors.New("客户端不存在")
	}

	// 3. Find RegisteredDevice by machine_code to get tenant_id
	device, err := database.DB.RegisteredDevice.Query().
		Where(registereddevice.MachineCode(client.MachineCode)).
		Only(ctx)
	if err != nil {
		return nil, errors.New("设备未注册")
	}

	if device.TenantID == nil {
		return nil, errors.New("设备未分配租户")
	}
	tenantID := *device.TenantID

	// 4. Resolve PlanSet: if tenant has plan_set_id, use it (if active); else use default
	planSetService := NewPlanSetService()
	planSet, err := planSetService.ResolvePlanSetForTenant(tenantID)
	if err != nil {
		return nil, errors.New("系统计费配置错误，请联系管理员")
	}

	// Verify plan set has both standard and global rate plans set
	if planSet.StandardPlanID == nil || planSet.GlobalRatePlanID == nil {
		return nil, errors.New("系统计费配置错误，请联系管理员")
	}

	// 5. Check tenant time balance
	tenantBalanceService := NewTenantBalanceService()
	tenantBalance, err := tenantBalanceService.GetOrCreateBalance(userID, tenantID)
	if err != nil {
		return nil, err
	}

	// 6. Get tenant to check global_enabled
	t, err := database.DB.Tenant.Get(ctx, tenantID)
	if err != nil {
		return nil, errors.New("租户不存在")
	}

	var balanceSource string
	var planID string
	var rateSnapshot int
	var rateUnitSnapshot string

	if tenantBalance.BalanceMinutes > 0 {
		// Use tenant balance
		balanceSource = "tenant"
		planID = *planSet.StandardPlanID
		rateSnapshot = 0
		rateUnitSnapshot = "hour"
	} else if t.GlobalEnabled == 1 && u.HasValidBalance() {
		// Use global balance
		balanceSource = "global"
		planID = *planSet.GlobalRatePlanID
		globalRatePlan, err := database.DB.BillingPlan.Get(ctx, *planSet.GlobalRatePlanID)
		if err != nil {
			return nil, errors.New("全局计费方案不存在")
		}
		rateSnapshot = globalRatePlan.Rate
		rateUnitSnapshot = globalRatePlan.Unit
	} else if tenantBalance.BalanceMinutes <= 0 && t.GlobalEnabled == 0 {
		return nil, errors.New("请先购买本店套餐")
	} else {
		return nil, errors.New("余额不足")
	}

	// 7. Create BillingSession with tenant_id, plan_set_id, plan_id
	now := time.Now()
	sessionBuilder := database.DB.BillingSession.Create().
		SetUserID(userID).
		SetClientID(clientID).
		SetPlanID(planID).
		SetTenantID(tenantID).
		SetPlanSetID(planSet.ID).
		SetStartedAt(now)
	if appID != nil {
		sessionBuilder = sessionBuilder.SetAppID(*appID)
	}
	session, err := sessionBuilder.Save(ctx)
	if err != nil {
		return nil, err
	}

	// 8. Create first BillingSessionSegment
	_, err = database.DB.BillingSessionSegment.Create().
		SetSessionID(session.ID).
		SetBalanceSource(balanceSource).
		SetRateSnapshot(rateSnapshot).
		SetRateUnitSnapshot(rateUnitSnapshot).
		SetStartedAt(now).
		Save(ctx)
	if err != nil {
		return nil, err
	}

	// 9. Query other active sessions on different devices (before remaining_seconds calc)
	otherSessions, err := database.DB.BillingSession.Query().
		Where(billingsession.UserID(userID), billingsession.ClientIDNEQ(clientID), billingsession.EndedAtIsNil()).
		WithClient().
		All(ctx)
	if err != nil {
		otherSessions = nil
	}
	var otherDeviceNames []string
	for _, os := range otherSessions {
		name := "未知设备"
		if os.Edges.Client != nil && os.Edges.Client.Name != "" {
			name = os.Edges.Client.Name
		}
		otherDeviceNames = append(otherDeviceNames, name)
	}
	totalSessions := 1 + len(otherSessions)

	// 10. Combined remaining seconds: tenant time + global time, divided by total sessions
	ratePerSecond := s.getRatePerSecond(rateSnapshot, rateUnitSnapshot)
	remainingSeconds := combinedRemainingSeconds(tenantBalance.BalanceMinutes, totalSessions, u.GetTotalBalance(), ratePerSecond)

	s.scheduleSessionExpiry(clientID, session.ID, userID, remainingSeconds)

	return &SessionStartResult{
		ID:                   session.ID,
		PlanID:               planID,
		PlanRateCents:        rateSnapshot,
		PlanUnit:             rateUnitSnapshot,
		BalanceCents:         u.GetTotalBalance(),
		RemainingSeconds:     remainingSeconds,
		BalanceSource:        balanceSource,
		TenantBalanceMinutes: tenantBalance.BalanceMinutes,
		GlobalBalanceCents:   u.GetTotalBalance(),
		OtherSessionCount:    len(otherSessions),
		OtherDeviceNames:     otherDeviceNames,
	}, nil
}

// Heartbeat processes a session heartbeat and deducts cost
func (s *SessionService) Heartbeat(sessionID, userID string) (*SessionHeartbeatResult, error) {
	ctx := context.Background()
	session, err := database.DB.BillingSession.Query().
		Where(billingsession.ID(sessionID), billingsession.UserID(userID)).
		Only(ctx)
	if err != nil {
		return nil, errors.New("会话不存在或无权限")
	}

	if session.EndedAt != nil {
		return nil, errors.New("会话已结束")
	}

	// Get active segment
	segment, err := s.getActiveSegment(sessionID)
	if err != nil {
		return nil, errors.New("会话段不存在")
	}

	// Get user
	u, err := database.DB.User.Get(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Get tenant balance
	tenantBalanceService := NewTenantBalanceService()
	tenantBalance, err := tenantBalanceService.GetBalance(userID, session.TenantID)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	elapsed := 60 // heartbeat interval in seconds

	if segment.BalanceSource == "tenant" {
		// Tenant balance flow
		err = ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
			// Lock session row to prevent race with EndSessionsByClientID
			lockedSession, err := tx.BillingSession.Query().
				Where(billingsession.ID(sessionID), billingsession.EndedAtIsNil()).
				ForUpdate().
				Only(ctx)
			if err != nil {
				return errors.New("会话已结束")
			}

			// Deduct 1 minute from tenant balance (with FIFO tracking)
			err = tenantBalanceService.DeductMinute(tx, ctx, userID, session.TenantID)
			if err != nil {
				// Balance exhausted - check if can switch to global
				tnt, _ := tx.Tenant.Get(ctx, session.TenantID)

				if tnt != nil && tnt.GlobalEnabled == 1 && u.HasValidBalance() {
					// Close current segment
					tx.BillingSessionSegment.UpdateOneID(segment.ID).
						SetEndedAt(now).
						SetDurationSec(segment.DurationSec + elapsed).
						Save(ctx)

					// Get global rate plan
					planSet, perr := tx.PlanSet.Query().
						Where(planset.ID(session.PlanSetID)).
						WithGlobalRatePlan().
						Only(ctx)
					if perr != nil || planSet.Edges.GlobalRatePlan == nil {
						return errors.New("全局计费方案不存在")
					}

					// Create new segment with global balance
					tx.BillingSessionSegment.Create().
						SetSessionID(sessionID).
						SetBalanceSource("global").
						SetRateSnapshot(planSet.Edges.GlobalRatePlan.Rate).
						SetRateUnitSnapshot(planSet.Edges.GlobalRatePlan.Unit).
						SetStartedAt(now).
						Save(ctx)

					// Update session plan_id to global rate plan
					tx.BillingSession.UpdateOneID(lockedSession.ID).
						SetPlanID(planSet.Edges.GlobalRatePlan.ID).
						Save(ctx)

					return nil
				}

				// Cannot switch to global - end session
				return errors.New("tenant_balance_exhausted")
			}

			// Update session
			tx.BillingSession.UpdateOneID(lockedSession.ID).
				AddTenantMinutesConsumed(1).
				AddDurationSec(elapsed).
				Save(ctx)

			// Update segment
			tx.BillingSessionSegment.UpdateOneID(segment.ID).
				AddMinutesConsumed(1).
				AddDurationSec(elapsed).
				Save(ctx)

			return nil
		})

		if err != nil {
			if err.Error() == "tenant_balance_exhausted" {
				// Force end session
				s.forceEndSessionDualBalance(sessionID, userID, session)
				return nil, errors.New("余额不足，会话已自动结束")
			}
			return nil, err
		}

		// Refresh balances
		tenantBalance, _ = tenantBalanceService.GetBalance(userID, session.TenantID)
		u, _ = database.DB.User.Get(ctx, userID)

		// Balance update is delivered via the HTTP heartbeat response;
		// the Wails BillingService emits ws:balance-update locally.

		// Count other active sessions to divide remaining time
		hbTotalSessions := 1 + s.countOtherActiveSessions(userID, sessionID)
		hbRate := s.getRatePerSecond(segment.RateSnapshot, segment.RateUnitSnapshot)
		remainingSeconds := combinedRemainingSeconds(tenantBalance, hbTotalSessions, u.GetTotalBalance(), hbRate)

		if remainingSeconds <= 0 {
			// Tenant balance landed exactly on a whole-minute boundary with no global
			// fallback left -- end now instead of leaving the session to hang until the
			// next tick would find DeductMinute failing.
			s.forceEndSessionDualBalance(sessionID, userID, session)
			return nil, errors.New("余额不足，会话已自动结束")
		}

		durationSec := int(now.Sub(session.StartedAt).Seconds())

		return &SessionHeartbeatResult{
			BalanceCents:         u.GetTotalBalance(),
			RemainingSeconds:     remainingSeconds,
			DurationSeconds:      durationSec,
			CostCents:            0,
			BalanceSource:        "tenant",
			TenantBalanceMinutes: tenantBalance,
			GlobalBalanceCents:   u.GetTotalBalance(),
		}, nil

	}

	// Global balance flow
	ratePerSecond := s.getRatePerSecond(segment.RateSnapshot, segment.RateUnitSnapshot)
	costCents := int(float64(elapsed) * ratePerSecond)
	if costCents < 1 {
		costCents = 1 // Minimum 1 cent per heartbeat
	}

	var realDeducted, bonusDeducted int
	var shouldForceEnd bool

	err = ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		// Lock session row to prevent race with EndSessionsByClientID
		_, err := tx.BillingSession.Query().
			Where(billingsession.ID(sessionID), billingsession.EndedAtIsNil()).
			ForUpdate().
			Only(ctx)
		if err != nil {
			return errors.New("会话已结束")
		}

		// Lock user row
		lockedUser, err := tx.User.Query().Where(user.ID(userID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}

		totalBalance := lockedUser.BalanceCents + lockedUser.BonusBalanceCents
		if totalBalance <= 0 {
			// Balance fully exhausted - end session (nothing to deduct, safe to rollback)
			return errors.New("global_balance_exhausted")
		}

		// If remaining balance is less than heartbeat cost, deduct whatever is left
		// and end the session after the transaction commits.
		// NOTE: We must NOT return an error here because that would roll back the
		// transaction, which would undo the balance deduction and cause an infinite
		// login loop.
		if totalBalance < costCents {
			costCents = totalBalance
			shouldForceEnd = true
		}

		// Two-tier deduction: real first, then bonus
		newBalance := lockedUser.BalanceCents
		newBonusBalance := lockedUser.BonusBalanceCents
		remaining := costCents

		if newBalance > 0 {
			if newBalance >= remaining {
				realDeducted = remaining
				newBalance -= remaining
				remaining = 0
			} else {
				realDeducted = newBalance
				remaining -= newBalance
				newBalance = 0
			}
		}

		if remaining > 0 {
			bonusDeducted = remaining
			newBonusBalance -= remaining
		}

		// Update user balance
		lockedUser.Update().
			SetBalanceCents(newBalance).
			SetBonusBalanceCents(newBonusBalance).
			Save(ctx)

		// FIFO: decrement real_cents_remaining on oldest global order
		if realDeducted > 0 {
			remainingReal := realDeducted
			orders, _ := tx.RechargeOrder.Query().
				Where(
					rechargeorder.Scope("global"),
					rechargeorder.UserID(userID),
					rechargeorder.Status(models.RechargeOrderStatusPaid),
					rechargeorder.RealCentsRemainingGT(0),
				).
				Order(ent.Asc(rechargeorder.FieldCreatedAt)).
				ForUpdate().
				All(ctx)
			for _, o := range orders {
				if remainingReal <= 0 {
					break
				}
				deduct := remainingReal
				if deduct > o.RealCentsRemaining {
					deduct = o.RealCentsRemaining
				}
				o.Update().AddRealCentsRemaining(-deduct).Save(ctx)
				remainingReal -= deduct
			}
		}

		// Update session
		tx.BillingSession.UpdateOneID(sessionID).
			AddGlobalRealCentsConsumed(realDeducted).
			AddGlobalBonusCentsConsumed(bonusDeducted).
			AddDurationSec(elapsed).
			Save(ctx)

		// Update segment
		tx.BillingSessionSegment.UpdateOneID(segment.ID).
			AddRealCentsConsumed(realDeducted).
			AddBonusCentsConsumed(bonusDeducted).
			AddDurationSec(elapsed).
			Save(ctx)

		// Return nil so the transaction COMMITS (deduction persists)
		return nil
	})

	if err != nil {
		if err.Error() == "global_balance_exhausted" {
			s.forceEndSessionDualBalance(sessionID, userID, session)
			return nil, errors.New("余额不足，会话已自动结束")
		}
		return nil, err
	}

	// Force-end AFTER transaction committed so the final deduction is persisted
	if shouldForceEnd {
		s.forceEndSessionDualBalance(sessionID, userID, session)
		return nil, errors.New("余额不足，会话已自动结束")
	}

	// Refresh balances
	u, _ = database.DB.User.Get(ctx, userID)

	// Balance update is delivered via the HTTP heartbeat response;
	// the Wails BillingService emits ws:balance-update locally.

	ratePerSecond = s.getRatePerSecond(segment.RateSnapshot, segment.RateUnitSnapshot)

	// Divide by total active sessions for this user
	hbTotalGlobal := 1 + s.countOtherActiveSessions(userID, sessionID)
	remainingSeconds := combinedRemainingSeconds(tenantBalance, hbTotalGlobal, u.GetTotalBalance(), ratePerSecond)

	if remainingSeconds <= 0 {
		s.forceEndSessionDualBalance(sessionID, userID, session)
		return nil, errors.New("余额不足，会话已自动结束")
	}

	durationSec := int(now.Sub(session.StartedAt).Seconds())

	return &SessionHeartbeatResult{
		BalanceCents:         u.GetTotalBalance(),
		RemainingSeconds:     remainingSeconds,
		DurationSeconds:      durationSec,
		CostCents:            costCents,
		BalanceSource:        "global",
		TenantBalanceMinutes: tenantBalance,
		GlobalBalanceCents:   u.GetTotalBalance(),
	}, nil
}

// runSessionTick runs one billing heartbeat for a session and, if the session is still active
// afterward, reschedules itself for the next tick via scheduleSessionExpiryForDevice. Because
// each session's chain of ticks is anchored to its own start time (not a shared global clock),
// every interval is a real ~60s (or less, for the final partial stretch), so Heartbeat's
// elapsed-per-tick assumption holds and the chain naturally lands on the exact moment balance
// reaches zero instead of overshooting or cutting off early.
func (s *SessionService) runSessionTick(machineCode, sessionID, userID string) {
	result, err := s.Heartbeat(sessionID, userID)
	if err != nil {
		// Heartbeat already handles force-end + session_end WS push for exhausted balance.
		// Any other error (session already ended by logout/quit/admin action, etc.) also
		// means there's nothing left to reschedule.
		logger.Error("billing", "Tick error for session %s: %v", sessionID, err)
		return
	}

	s.scheduleSessionExpiryForDevice(machineCode, sessionID, userID, result.RemainingSeconds)
}

// getActiveSegment returns the active segment for a session
func (s *SessionService) getActiveSegment(sessionID string) (*ent.BillingSessionSegment, error) {
	return database.DB.BillingSessionSegment.Query().
		Where(billingsessionsegment.SessionID(sessionID), billingsessionsegment.EndedAtIsNil()).
		Only(context.Background())
}

// scheduleSessionExpiry (re)schedules a session's next billing tick so it fires at most 60s out,
// or sooner if less than 60s of balance remains. This is both how a session's tick chain gets
// started (from startSessionInternal, or a recharge pushing the cutoff further out) and how each
// tick reschedules itself (via runSessionTick) once Heartbeat reports the balance still active.
func (s *SessionService) scheduleSessionExpiry(clientID, sessionID, userID string, remainingSeconds int) {
	client, err := database.DB.DeviceClient.Query().
		Where(deviceclient.ID(clientID)).
		Select(deviceclient.FieldMachineCode).
		Only(context.Background())
	if err != nil {
		return
	}
	s.scheduleSessionExpiryForDevice(client.MachineCode, sessionID, userID, remainingSeconds)
}

// scheduleSessionExpiryForDevice is scheduleSessionExpiry's underlying logic, split out so
// callers that already have the device in hand (e.g. a recharge push, which walks
// DeviceStateService's in-memory device list) can reschedule without a redundant
// client_id -> machine_code DB round trip.
//
// The delay is capped at 60s: with more than a minute of balance left there's nothing to gain
// by waiting longer between billing deductions, and capping keeps every session's tick chain
// anchored to its own cadence rather than drifting. With less than a minute left, scheduling the
// next tick for exactly that remainder is what lets the session end within moments of the
// balance actually reaching zero instead of overshooting to the next round tick.
func (s *SessionService) scheduleSessionExpiryForDevice(machineCode, sessionID, userID string, remainingSeconds int) {
	if remainingSeconds <= 0 {
		// Nothing to arm a timer for -- e.g. a brand-new session whose starting balance
		// rounds down to under a second of runway (tiny balance vs. a high rate, or split
		// thin across several concurrent sessions). Heartbeat's own remainingSeconds<=0
		// checks only run on ticks that this same timer chain would have produced, so
		// without this the session would never get a first tick and would run un-billed
		// and un-timed-out indefinitely. End it now instead.
		s.endSessionIfStillActive(sessionID, userID)
		return
	}
	if machineCode == "" {
		return
	}
	delay := remainingSeconds
	if delay > 60 {
		delay = 60
	}
	expiryTime := time.Now().Add(time.Duration(delay) * time.Second)
	GetDeviceStateService().SetSessionExpiry(machineCode, expiryTime, func() {
		s.runSessionTick(machineCode, sessionID, userID)
	})
}

// endSessionIfStillActive re-checks the session is still active (it may have already ended
// via logout, a previous exhaustion, etc.) before force-ending it. Used where a caller needs
// to end a session by ID without already having it loaded.
func (s *SessionService) endSessionIfStillActive(sessionID, userID string) {
	session, err := database.DB.BillingSession.Query().
		Where(billingsession.ID(sessionID), billingsession.UserID(userID)).
		Only(context.Background())
	if err != nil {
		return
	}
	if session.EndedAt != nil {
		return
	}
	s.forceEndSessionDualBalance(sessionID, userID, session)
}

// forceEndSessionDualBalance force-ends a session when balance is exhausted (dual-balance version)
func (s *SessionService) forceEndSessionDualBalance(sessionID, userID string, session *ent.BillingSession) {
	ctx := context.Background()
	now := time.Now()
	durationSec := int(now.Sub(session.StartedAt).Seconds())

	// Ask the device to upload its Eden save profile and close app logs before
	// the session is torn down -- otherwise a balance/time-exhausted logout
	// (unlike an explicit quit, which goes through EndSessionsByClientID)
	// never asks the device to save, and game progress is lost.
	requestSaveUploadIfNeeded(session.ClientID, sessionID)
	NewAppLogService().CloseOpenAppLogs(sessionID, "balance_zero")

	// Close active segment
	segment, err := s.getActiveSegment(sessionID)
	if err == nil {
		segment.Update().
			SetEndedAt(now).
			SetDurationSec(int(now.Sub(segment.StartedAt).Seconds())).
			Save(ctx)
	}

	// Calculate total cost from all segments
	totalCost := s.sumSegmentCosts(sessionID)

	// Update session as ended
	session.Update().
		SetEndedAt(now).
		SetDurationSec(durationSec).
		SetTotalCost(totalCost).
		Save(ctx)

	// Get client info for WebSocket push
	client, err := database.DB.DeviceClient.Get(ctx, session.ClientID)
	if err == nil {
		// Clear ActiveSessionID so the billing ticker skips this device
		deviceStateService := GetDeviceStateService()
		deviceStateService.SetActiveSession(client.MachineCode, "")
		deviceStateService.ClearSessionExpiry(client.MachineCode)

		// Deactivate the user_clients DB record (set status=0), same as an explicit
		// logout -- otherwise a balance-exhausted auto-logout leaves the device
		// showing up in the H5 active-client list even though it's back at idle.
		if err := NewUserClientService().DeactivateClientByMachineCode(client.MachineCode); err != nil {
			logger.Error("session", "Error deactivating client on balance-exhausted logout: machineCode=%s, err=%v", client.MachineCode, err)
		}

		// Update device state to idle (session ended)
		deviceStateService.UpdateDeviceState(client.MachineCode, DeviceStateIdle)
		deviceStateService.UnbindUser(client.MachineCode)

		// Get fresh QR URL and free_play for device_state_change
		registeredDeviceService := GetRegisteredDeviceService()
		freePlay := registeredDeviceService.GetFreePlayByMachineCode(client.MachineCode)

		// Generate QR URL (need AuthService, so use GetWeChatOAService directly)
		qrURL := ""
		sceneStr := fmt.Sprintf("bind:%s", client.MachineCode)
		oaService := GetWeChatOAService()
		if oaService != nil {
			if url, err := oaService.CreateParametricQR(sceneStr); err == nil {
				qrURL = url
			}
		}

		// Send single device_state_change with session_end event
		deviceStateService.SendMessage(client.MachineCode, "device_state_change", map[string]interface{}{
			"event":     "session_end",
			"state":     "idle",
			"qr_url":    qrURL,
			"free_play": freePlay,
			"session_summary": map[string]interface{}{
				"reason":           "balance_zero",
				"duration_seconds": durationSec,
				"total_cost_cents": totalCost,
				"balance_cents":    0,
			},
		})
	}
}

// sumSegmentCosts sums real_cents_consumed + bonus_cents_consumed across all
// segments of a session. Segment counts per session are small, so summing in
// Go avoids needing ent's lower-level aggregate query API.
func (s *SessionService) sumSegmentCosts(sessionID string) int {
	segments, err := database.DB.BillingSessionSegment.Query().
		Where(billingsessionsegment.SessionID(sessionID)).
		All(context.Background())
	if err != nil {
		return 0
	}
	total := 0
	for _, seg := range segments {
		total += seg.RealCentsConsumed + seg.BonusCentsConsumed
	}
	return total
}

// EndSessionsByDevice ends all active sessions for a device (triggered by WS disconnect)
func (s *SessionService) EndSessionsByDevice(machineCode, reason string) error {
	GetDeviceStateService().ClearSessionExpiry(machineCode)

	// Find the currently active DeviceClient for this machine. Shared devices
	// accumulate one DeviceClient row per user who has ever bound to them (see
	// UserClientService.GetClientByMachineCode), so status+ordering picks the one
	// actually in use rather than an arbitrary historical row.
	client, err := database.DB.DeviceClient.Query().
		Where(deviceclient.MachineCode(machineCode), deviceclient.Status(1)).
		Order(ent.Desc(deviceclient.FieldLastActiveAt)).
		First(context.Background())
	if err != nil {
		// No active client found, nothing to clean up
		return nil
	}

	// Release any moonlight host occupied by this device. Android's GameLauncher.kt
	// builds the occupancy key as "hostID:machineCode" (see client-android), so the
	// connection's in-memory HostID (metadata only, not part of device identity -- see
	// DeviceInfo.HostID) is used here purely to reconstruct that same key.
	if device, derr := GetDeviceStateService().GetDevice(machineCode); derr == nil && device.HostID != "" {
		moonlightDeviceID := device.HostID + ":" + machineCode
		if err := GetMoonlightHostService().ReleaseHost(moonlightDeviceID); err != nil {
			logger.Error("session", "Failed to release moonlight host for device %s: %v", moonlightDeviceID, err)
		}
	}

	return s.EndSessionsByClientID(client.ID, reason)
}

// requestSaveUploadIfNeeded checks whether ANY Eden (Switch emulator) title
// was launched during this session -- not just whichever one is still open --
// since Eden keeps every title's save under one shared on-device profile, so
// a user who played two games this session leaves both behind either way.
// If so, asks the device to upload its whole save profile for this user
// before the session's app logs are closed.
func requestSaveUploadIfNeeded(clientID, sessionID string) {
	if !GetSaveDataService().IsEnabled() {
		return
	}

	ctx := context.Background()
	appLogs, err := database.DB.SessionAppLog.Query().
		Where(sessionapplog.SessionID(sessionID)).
		Select(sessionapplog.FieldAppID).
		All(ctx)
	if err != nil || len(appLogs) == 0 {
		return
	}
	appIDs := make([]string, len(appLogs))
	for i, l := range appLogs {
		appIDs[i] = l.AppID
	}

	edenCount, err := database.DB.App.Query().
		Where(app.IDIn(appIDs...), app.LaunchType("eden")).
		Count(ctx)
	if err != nil || edenCount == 0 {
		return // no Eden title was played this session
	}

	session, err := database.DB.BillingSession.Query().
		Where(billingsession.ID(sessionID)).
		Select(billingsession.FieldUserID).
		Only(ctx)
	if err != nil {
		return
	}

	client, err := database.DB.DeviceClient.Get(ctx, clientID)
	if err != nil {
		return
	}

	GetDeviceStateService().SendMessage(client.MachineCode, "save_upload_requested", map[string]string{
		"user_id": session.UserID,
	})
}

// EndSessionsByClientID ends all active sessions for a client (cleanup method)
func (s *SessionService) EndSessionsByClientID(clientID, reason string) error {
	ctx := context.Background()

	// Find all active session IDs for this client (lightweight query)
	sessionIDs, err := database.DB.BillingSession.Query().
		Where(billingsession.ClientID(clientID), billingsession.EndedAtIsNil()).
		IDs(ctx)
	if err != nil {
		return err
	}

	if len(sessionIDs) == 0 {
		return nil
	}

	// Close app logs for all sessions being ended. For any Eden (Switch
	// emulator) app still open, ask the device to upload its save data
	// first -- the local save folder gets reused/overwritten as soon as
	// the next user's session starts, so this has to happen before close.
	appLogSvc := NewAppLogService()
	for _, sid := range sessionIDs {
		requestSaveUploadIfNeeded(clientID, sid)
		appLogSvc.CloseOpenAppLogs(sid, reason)
	}

	// End each session with proper locking to prevent race with heartbeat
	for _, sessionID := range sessionIDs {
		// Use a transaction with row-level locking to prevent heartbeat race condition
		err := ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
			// Lock the session row with FOR UPDATE to block concurrent heartbeat updates
			session, err := tx.BillingSession.Query().
				Where(billingsession.ID(sessionID), billingsession.EndedAtIsNil()).
				ForUpdate().
				Only(ctx)
			if err != nil {
				if ent.IsNotFound(err) {
					// Session already ended by another thread (e.g., balance exhaustion)
					return nil
				}
				return err
			}

			now := time.Now()
			durationSec := int(now.Sub(session.StartedAt).Seconds())

			// Close active segment
			segment, err := tx.BillingSessionSegment.Query().
				Where(billingsessionsegment.SessionID(sessionID), billingsessionsegment.EndedAtIsNil()).
				Only(ctx)
			if err == nil {
				segment.Update().
					SetEndedAt(now).
					SetDurationSec(int(now.Sub(segment.StartedAt).Seconds())).
					Save(ctx)
			}

			// Calculate total cost from all segments
			segments, _ := tx.BillingSessionSegment.Query().
				Where(billingsessionsegment.SessionID(sessionID)).
				All(ctx)
			totalCost := 0
			for _, seg := range segments {
				totalCost += seg.RealCentsConsumed + seg.BonusCentsConsumed
			}

			// Update session to mark as ended
			_, err = session.Update().
				SetEndedAt(now).
				SetDurationSec(durationSec).
				SetTotalCost(totalCost).
				Save(ctx)
			return err
		})

		if err != nil {
			// Log error but continue with other sessions
			logger.Error("session", "Error ending session %s: %v", sessionID, err)
		}
	}

	return nil
}

// GetActiveSessionByClientID returns active session for a client (if any)
func (s *SessionService) GetActiveSessionByClientID(clientID string) (*ent.BillingSession, error) {
	return database.DB.BillingSession.Query().
		Where(billingsession.ClientID(clientID), billingsession.EndedAtIsNil()).
		WithUser().
		WithClient().
		WithApp().
		WithPlan().
		Only(context.Background())
}

// GetActiveSessionByUserID returns active session for a user (if any)
func (s *SessionService) GetActiveSessionByUserID(userID string) (*ent.BillingSession, error) {
	return database.DB.BillingSession.Query().
		Where(billingsession.UserID(userID), billingsession.EndedAtIsNil()).
		WithUser().
		WithClient().
		WithApp().
		WithPlan().
		Only(context.Background())
}

// CloseOrphanedSessions closes all sessions and segments left open from a previous server run.
// Should be called on startup before the billing ticker begins.
func (s *SessionService) CloseOrphanedSessions() error {
	ctx := context.Background()
	now := time.Now()

	// Close orphaned segments first
	if _, err := database.DB.BillingSessionSegment.Update().
		Where(billingsessionsegment.EndedAtIsNil()).
		SetEndedAt(now).
		Save(ctx); err != nil {
		return err
	}

	// Close orphaned sessions, computing total_cost from segments
	sessions, err := database.DB.BillingSession.Query().Where(billingsession.EndedAtIsNil()).All(ctx)
	if err != nil {
		return err
	}

	for _, session := range sessions {
		durationSec := int(now.Sub(session.StartedAt).Seconds())
		totalCost := s.sumSegmentCosts(session.ID)

		session.Update().
			SetEndedAt(now).
			SetDurationSec(durationSec).
			SetTotalCost(totalCost).
			Save(ctx)
	}

	if len(sessions) > 0 {
		logger.Info("session", "Closed %d orphaned sessions on startup", len(sessions))
	}

	return nil
}

// SessionReconnectData contains all state the client needs after a WS reconnect
type SessionReconnectData struct {
	SessionID            string                 `json:"session_id"`
	BalanceSource        string                 `json:"balance_source"`
	PlanRateCents        int                    `json:"plan_rate_cents"`
	PlanUnit             string                 `json:"plan_unit"`
	RemainingSeconds     int                    `json:"remaining_seconds"`
	BalanceCents         int                    `json:"balance_cents"`
	TenantBalanceMinutes int                    `json:"tenant_balance_minutes"`
	GlobalBalanceCents   int                    `json:"global_balance_cents"`
	User                 map[string]interface{} `json:"user"`
	OtherSessionCount    int                    `json:"other_session_count"`
}

// GetSessionReconnectData fetches everything the client needs to resume a session
func (s *SessionService) GetSessionReconnectData(sessionID string) (*SessionReconnectData, error) {
	ctx := context.Background()
	session, err := database.DB.BillingSession.Query().
		Where(billingsession.ID(sessionID), billingsession.EndedAtIsNil()).
		WithUser().
		Only(ctx)
	if err != nil {
		return nil, err
	}

	// Get active segment for balance source and rate
	segment, err := s.getActiveSegment(sessionID)
	if err != nil {
		return nil, err
	}

	// Count other active sessions for this user
	otherSessionCount := s.countOtherActiveSessions(session.UserID, sessionID)
	reconTotalSessions := 1 + otherSessionCount

	// Fetch both balance pools
	var tenantMinutes int
	tenantBalanceService := NewTenantBalanceService()
	if session.TenantID != "" {
		tb, err := tenantBalanceService.GetBalance(session.UserID, session.TenantID)
		if err == nil {
			tenantMinutes = tb
		}
	}

	var globalCents int
	var balanceCents int
	var userMap map[string]interface{}
	if session.Edges.User != nil {
		globalCents = session.Edges.User.GetTotalBalance()
		balanceCents = globalCents
		userMap = map[string]interface{}{
			"id":         session.Edges.User.ID,
			"nickname":   session.Edges.User.Nickname,
			"avatar_url": session.Edges.User.AvatarURL,
		}
	}

	// Combined remaining: tenant time + global time
	ratePerSecond := s.getRatePerSecond(segment.RateSnapshot, segment.RateUnitSnapshot)
	remainingSeconds := combinedRemainingSeconds(tenantMinutes, reconTotalSessions, globalCents, ratePerSecond)

	return &SessionReconnectData{
		SessionID:            sessionID,
		BalanceSource:        segment.BalanceSource,
		PlanRateCents:        segment.RateSnapshot,
		PlanUnit:             segment.RateUnitSnapshot,
		RemainingSeconds:     remainingSeconds,
		BalanceCents:         balanceCents,
		TenantBalanceMinutes: tenantMinutes,
		GlobalBalanceCents:   globalCents,
		User:                 userMap,
		OtherSessionCount:    otherSessionCount,
	}, nil
}

// CalculateSessionCost calculates the current cost of an active session
func (s *SessionService) CalculateSessionCost(session *ent.BillingSession) int {
	if session.EndedAt != nil {
		// Session already ended, return stored cost
		return session.TotalCost
	}

	// Calculate duration from start to now
	durationSec := int(time.Since(session.StartedAt).Seconds())

	// Get the plan (already preloaded)
	if session.Edges.Plan == nil {
		return 0
	}

	return s.calculateCost(session.Edges.Plan, durationSec)
}
