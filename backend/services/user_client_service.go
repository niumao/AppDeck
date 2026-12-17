package services

import (
	"context"
	"errors"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/deviceclient"
)

type UserClientService struct{}

func NewUserClientService() *UserClientService {
	return &UserClientService{}
}

func (s *UserClientService) GetActiveClients(userID string) ([]*ent.DeviceClient, error) {
	return database.DB.DeviceClient.Query().
		Where(deviceclient.UserID(userID), deviceclient.Status(1)).
		Order(ent.Desc(deviceclient.FieldLastActiveAt)).
		Limit(3).
		All(context.Background())
}

func (s *UserClientService) GetClientByID(id string) (*ent.DeviceClient, error) {
	return database.DB.DeviceClient.Get(context.Background(), id)
}

func (s *UserClientService) CreateOrUpdateClient(userID, name, deviceID string) (string, error) {
	ctx := context.Background()
	client, err := database.DB.DeviceClient.Query().
		Where(deviceclient.UserID(userID), deviceclient.DeviceID(deviceID)).
		Only(ctx)

	now := time.Now()
	if err != nil {
		client, err = database.DB.DeviceClient.Create().
			SetUserID(userID).
			SetName(name).
			SetDeviceID(deviceID).
			SetLastActiveAt(now).
			SetStatus(1).
			Save(ctx)
		if err != nil {
			return "", err
		}
	} else {
		client, err = client.Update().
			SetName(name).
			SetLastActiveAt(now).
			SetStatus(1).
			Save(ctx)
		if err != nil {
			return "", err
		}
	}

	count, _ := database.DB.DeviceClient.Query().
		Where(deviceclient.UserID(userID), deviceclient.Status(1)).
		Count(ctx)

	if count > 3 {
		oldestClient, err := database.DB.DeviceClient.Query().
			Where(deviceclient.UserID(userID), deviceclient.Status(1), deviceclient.IDNEQ(client.ID)).
			Order(ent.Asc(deviceclient.FieldLastActiveAt)).
			First(ctx)
		if err == nil {
			oldestClient.Update().SetStatus(0).Save(ctx)

			// End billing sessions for the evicted client
			sessionService := NewSessionService()
			sessionService.EndSessionsByClientID(oldestClient.ID, "client_evicted")
		}
	}

	return client.ID, nil
}

func (s *UserClientService) QuitClient(id, userID string) error {
	ctx := context.Background()
	client, err := database.DB.DeviceClient.Query().
		Where(deviceclient.ID(id), deviceclient.UserID(userID)).
		Only(ctx)
	if err != nil {
		return errors.New("客户端不存在或无权限")
	}

	// NOTE: Session ending is handled by the caller (handler) via EndSessionsByDevice
	// which properly handles incremental billing and balance deduction.
	// The old logic here would call EndSession which does NOT deduct balance.

	_, err = client.Update().SetStatus(0).Save(ctx)
	return err
}

// GetAllClientsWithDetails gets all clients with user and plan details (admin)
func (s *UserClientService) GetAllClientsWithDetails() ([]*ent.DeviceClient, error) {
	return database.DB.DeviceClient.Query().
		WithUser().
		WithPlan().
		Order(ent.Desc(deviceclient.FieldCreatedAt)).
		All(context.Background())
}

// CreateClientAssociation creates a new client association (admin)
func (s *UserClientService) CreateClientAssociation(userID, machineID string, planID *string, steamID string) (string, error) {
	ctx := context.Background()
	builder := database.DB.DeviceClient.Create().
		SetUserID(userID).
		SetMachineID(machineID).
		SetDeviceID(machineID).
		SetName("Client-" + machineID[:8]).
		SetSteamID(steamID).
		SetLastActiveAt(time.Now()).
		SetStatus(1)
	if planID != nil {
		builder = builder.SetPlanID(*planID)
	}

	client, err := builder.Save(ctx)
	if err != nil {
		return "", err
	}

	return client.ID, nil
}

// CreateOrUpdateClientByMachineCode creates or updates client with machine_code
func (s *UserClientService) CreateOrUpdateClientByMachineCode(userID, deviceName, machineCode string) (string, error) {
	ctx := context.Background()
	client, err := database.DB.DeviceClient.Query().
		Where(deviceclient.UserID(userID), deviceclient.MachineCode(machineCode)).
		Only(ctx)

	now := time.Now()
	if err != nil {
		// Create new client
		client, err = database.DB.DeviceClient.Create().
			SetUserID(userID).
			SetName(deviceName).
			SetMachineCode(machineCode).
			SetMachineID(machineCode).  // Use machine_code as machine_id
			SetDeviceID(machineCode).   // Use machine_code as device_id
			SetLastActiveAt(now).
			SetStatus(1).
			Save(ctx)
		if err != nil {
			return "", err
		}
	} else {
		// Update existing client
		client, err = client.Update().
			SetName(deviceName).
			SetLastActiveAt(now).
			SetStatus(1).
			Save(ctx)
		if err != nil {
			return "", err
		}
	}

	// Check and revoke oldest client if count > 3
	count, _ := database.DB.DeviceClient.Query().
		Where(deviceclient.UserID(userID), deviceclient.Status(1)).
		Count(ctx)

	if count > 3 {
		oldestClient, err := database.DB.DeviceClient.Query().
			Where(deviceclient.UserID(userID), deviceclient.Status(1), deviceclient.IDNEQ(client.ID)).
			Order(ent.Asc(deviceclient.FieldLastActiveAt)).
			First(ctx)
		if err == nil {
			oldestClient.Update().SetStatus(0).Save(ctx)

			// End billing sessions for the evicted client
			sessionService := NewSessionService()
			sessionService.EndSessionsByClientID(oldestClient.ID, "client_evicted")

			if oldestClient.MachineCode != "" {
				deviceStateService := GetDeviceStateService()
				deviceStateService.SetActiveSession(oldestClient.MachineCode, "")
				deviceStateService.SendMessage(oldestClient.MachineCode, "session_end", map[string]interface{}{
					"reason": "client_evicted",
				})
				deviceStateService.UnbindUser(oldestClient.MachineCode)
				deviceStateService.UpdateDeviceState(oldestClient.MachineCode, DeviceStateIdle)
				deviceStateService.SendMessage(oldestClient.MachineCode, "device_state_change", map[string]interface{}{
					"state": "idle",
				})
			}
		}
	}

	return client.ID, nil
}

// DeactivateClientByMachineCode sets status=0 for the active DeviceClient matching machine_code
func (s *UserClientService) DeactivateClientByMachineCode(machineCode string) error {
	_, err := database.DB.DeviceClient.Update().
		Where(deviceclient.MachineCode(machineCode), deviceclient.Status(1)).
		SetStatus(0).
		Save(context.Background())
	return err
}

// GetClientByMachineCode gets the currently active DeviceClient for a machine_code.
// Shared devices accumulate one DeviceClient row per user who has ever bound to them, so
// without the status filter and explicit ordering we'd return an arbitrary historical row
// instead of the one actually in use.
func (s *UserClientService) GetClientByMachineCode(machineCode string) (*ent.DeviceClient, error) {
	return database.DB.DeviceClient.Query().
		WithUser().
		WithPlan().
		Where(deviceclient.MachineCode(machineCode), deviceclient.Status(1)).
		Order(ent.Desc(deviceclient.FieldLastActiveAt)).
		First(context.Background())
}
