package services

import (
	"context"
	"log"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/sessionapplog"
)

type AppLogService struct{}

func NewAppLogService() *AppLogService {
	return &AppLogService{}
}

// CreateAppLog creates a new app log entry. Auto-closes any prior open log with reason "user_switch".
func (s *AppLogService) CreateAppLog(sessionID, appID, appName string) error {
	// Close any open app log for this session first
	s.CloseOpenAppLogs(sessionID, "user_switch")

	_, err := database.DB.SessionAppLog.Create().
		SetSessionID(sessionID).
		SetAppID(appID).
		SetAppName(appName).
		SetLaunchedAt(time.Now()).
		Save(context.Background())
	return err
}

// EndAppLog closes the open app log for this session with the given reason.
func (s *AppLogService) EndAppLog(sessionID, reason string) error {
	ctx := context.Background()
	appLog, err := database.DB.SessionAppLog.Query().
		Where(sessionapplog.SessionID(sessionID), sessionapplog.QuitAtIsNil()).
		Order(ent.Desc(sessionapplog.FieldLaunchedAt)).
		First(ctx)
	if err != nil {
		return err // No open log found
	}

	now := time.Now()
	durationSec := int(now.Sub(appLog.LaunchedAt).Seconds())

	_, err = appLog.Update().
		SetQuitAt(now).
		SetQuitReason(reason).
		SetDurationSec(durationSec).
		Save(ctx)
	return err
}

// CloseOpenAppLogs closes all open app logs for a session (used on logout/session end).
func (s *AppLogService) CloseOpenAppLogs(sessionID, reason string) {
	database.DB.SessionAppLog.Update().
		Where(sessionapplog.SessionID(sessionID), sessionapplog.QuitAtIsNil()).
		SetQuitAt(time.Now()).
		SetQuitReason(reason).
		Save(context.Background())
}

// CloseOrphanedAppLogs closes all app logs left open from a previous server run.
func (s *AppLogService) CloseOrphanedAppLogs() {
	n, err := database.DB.SessionAppLog.Update().
		Where(sessionapplog.QuitAtIsNil()).
		SetQuitAt(time.Now()).
		SetQuitReason("server_restart").
		Save(context.Background())
	if err == nil && n > 0 {
		log.Printf("Closed %d orphaned app logs on startup", n)
	}
}
