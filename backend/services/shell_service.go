package services

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/shelllog"
)

type ShellResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

const DefaultShellHistoryLimit = 50

type ShellService struct {
	pending map[string]chan *ShellResult
	mu      sync.Mutex
}

var (
	shellService     *ShellService
	shellServiceOnce sync.Once
)

func GetShellService() *ShellService {
	shellServiceOnce.Do(func() {
		shellService = &ShellService{
			pending: make(map[string]chan *ShellResult),
		}
	})
	return shellService
}

func (s *ShellService) ExecuteRemoteCommand(hostID, machineCode, command, adminUser string) (*ent.ShellLog, error) {
	ctx := context.Background()

	// 1. Create ShellLog record (status=pending)
	shellLog, err := database.DB.ShellLog.Create().
		SetMachineCode(machineCode).
		SetCommand(command).
		SetStatus("pending").
		SetExitCode(-1).
		SetExecutedBy(adminUser).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create shell log: %w", err)
	}

	// Prune old entries beyond the per-device history limit
	s.pruneHistory(machineCode, DefaultShellHistoryLimit)

	// 2. Register channel in pending map
	ch := make(chan *ShellResult, 1)
	s.mu.Lock()
	s.pending[shellLog.ID] = ch
	s.mu.Unlock()

	// 7. Cleanup: always delete channel from map
	defer func() {
		s.mu.Lock()
		delete(s.pending, shellLog.ID)
		s.mu.Unlock()
	}()

	// 3. Send shell_exec WS message
	deviceStateService := GetDeviceStateService()
	sendErr := deviceStateService.SendMessage(hostID, machineCode, "shell_exec", map[string]interface{}{
		"command_id": shellLog.ID,
		"command":    command,
	})
	if sendErr != nil {
		updated, _ := shellLog.Update().
			SetStatus("error").
			SetStderr("Failed to send command to device: " + sendErr.Error()).
			Save(ctx)
		if updated == nil {
			updated = shellLog
		}
		return updated, fmt.Errorf("failed to send command to device: %w", sendErr)
	}

	startTime := time.Now()

	// 4. Wait on channel with 30s timeout
	select {
	case result := <-ch:
		// 5. On result: update ShellLog in DB
		durationMs := int(time.Since(startTime).Milliseconds())
		updated, err := shellLog.Update().
			SetStdout(result.Stdout).
			SetStderr(result.Stderr).
			SetExitCode(result.ExitCode).
			SetStatus("completed").
			SetDurationMs(durationMs).
			Save(ctx)
		if err != nil {
			return shellLog, nil
		}
		return updated, nil

	case <-time.After(30 * time.Second):
		// 6. On timeout: update ShellLog status=timeout
		durationMs := int(time.Since(startTime).Milliseconds())
		updated, err := shellLog.Update().
			SetStatus("timeout").
			SetStderr("Command timed out after 30 seconds").
			SetDurationMs(durationMs).
			Save(ctx)
		if err != nil {
			updated = shellLog
		}
		return updated, fmt.Errorf("command timed out after 30 seconds")
	}
}

func (s *ShellService) DeliverResult(commandID, stdout, stderr string, exitCode int) {
	s.mu.Lock()
	ch, exists := s.pending[commandID]
	s.mu.Unlock()

	if !exists {
		log.Printf("[shell] No pending channel for command_id=%s, ignoring result", commandID)
		return
	}

	// Non-blocking send
	select {
	case ch <- &ShellResult{
		Stdout:   stdout,
		Stderr:   stderr,
		ExitCode: exitCode,
	}:
	default:
		log.Printf("[shell] Channel full for command_id=%s, dropping result", commandID)
	}
}

func (s *ShellService) GetHistory(machineCode string, limit, offset int) ([]*ent.ShellLog, int64, error) {
	ctx := context.Background()
	query := database.DB.ShellLog.Query().Where(shelllog.MachineCode(machineCode))

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	logs, err := query.Order(ent.Desc(shelllog.FieldCreatedAt)).Limit(limit).Offset(offset).All(ctx)
	return logs, int64(total), err
}

// pruneHistory deletes the oldest shell logs for a device, keeping only the most recent `keep` entries.
func (s *ShellService) pruneHistory(machineCode string, keep int) {
	ctx := context.Background()
	count, err := database.DB.ShellLog.Query().Where(shelllog.MachineCode(machineCode)).Count(ctx)
	if err != nil || count <= keep {
		return
	}

	// Find the created_at cutoff: the Nth newest entry
	cutoff, err := database.DB.ShellLog.Query().
		Where(shelllog.MachineCode(machineCode)).
		Order(ent.Desc(shelllog.FieldCreatedAt)).
		Offset(keep).
		Limit(1).
		Only(ctx)
	if err != nil {
		return
	}

	n, err := database.DB.ShellLog.Delete().
		Where(shelllog.MachineCode(machineCode), shelllog.CreatedAtLTE(cutoff.CreatedAt)).
		Exec(ctx)
	if err == nil && n > 0 {
		log.Printf("[shell] Pruned %d old shell logs for device %s (limit=%d)", n, machineCode, keep)
	}
}
