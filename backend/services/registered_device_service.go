package services

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/registereddevice"
)

// deviceSignatureSkew is the max allowed difference between a signed request's
// timestamp and server time. Bounds the replay window of a captured signature
// without requiring a nonce store.
const deviceSignatureSkew = 5 * time.Minute

type RegisteredDeviceService struct{}

var registeredDeviceServiceInstance *RegisteredDeviceService

// NewRegisteredDeviceService returns the singleton registered device service instance
func NewRegisteredDeviceService() *RegisteredDeviceService {
	if registeredDeviceServiceInstance == nil {
		registeredDeviceServiceInstance = &RegisteredDeviceService{}
	}
	return registeredDeviceServiceInstance
}

// GetRegisteredDeviceService returns the singleton instance
func GetRegisteredDeviceService() *RegisteredDeviceService {
	return NewRegisteredDeviceService()
}

// CheckOrRegister checks if device exists and returns status, or creates pending record if new.
// publicKey (base64 Ed25519) is pinned once: set on first sight (create, or the first update that
// finds an empty public_key on an existing row) and never overwritten afterward, so a later
// request can't hijack an already-keyed device by offering a different key under the same
// machine_code.
//
// publicKey is required and must already be a valid base64-encoded Ed25519 key -- the caller
// (handlers/client/device_register.go CheckRegistration) validates presence/format/length before
// calling this, since a device that never proves it holds a keypair can never be signature-checked
// (VerifySignature/HasPublicKey have nothing to pin to).
func (s *RegisteredDeviceService) CheckOrRegister(machineCode, ip, publicKey string) (string, error) {
	ctx := context.Background()
	device, err := database.DB.RegisteredDevice.Query().Where(registereddevice.MachineCode(machineCode)).Only(ctx)

	now := time.Now()

	if err != nil {
		if ent.IsNotFound(err) {
			// Device doesn't exist - auto-create as pending
			_, err := database.DB.RegisteredDevice.Create().
				SetMachineCode(machineCode).
				SetDeviceName("").
				SetStatus("pending").
				SetIP(ip).
				SetLastAttemptAt(now).
				SetPublicKey(publicKey).
				Save(ctx)
			if err != nil {
				return "", err
			}

			return "pending", nil
		}
		return "", err
	}

	// Device exists - update IP and LastAttemptAt
	update := device.Update().SetIP(ip).SetLastAttemptAt(now)
	if device.PublicKey == "" && publicKey != "" {
		update = update.SetPublicKey(publicKey)
	}
	if _, err := update.Save(ctx); err != nil {
		return "", err
	}

	return device.Status, nil
}

// EnsurePendingRecord creates a "pending" record for an unknown device so it
// appears in the admin panel for approval. If the device already exists (any
// status), it only updates IP and LastAttemptAt. This is called from the
// DeviceAuthMiddleware on every 403 rejection, so it must be idempotent.
func (s *RegisteredDeviceService) EnsurePendingRecord(machineCode, ip string) {
	if machineCode == "" {
		return
	}

	ctx := context.Background()
	now := time.Now()
	device, err := database.DB.RegisteredDevice.Query().Where(registereddevice.MachineCode(machineCode)).Only(ctx)

	if ent.IsNotFound(err) {
		database.DB.RegisteredDevice.Create().
			SetMachineCode(machineCode).
			SetStatus("pending").
			SetIP(ip).
			SetLastAttemptAt(now).
			Save(ctx)
		return
	}

	if err == nil {
		device.Update().SetIP(ip).SetLastAttemptAt(now).Save(ctx)
	}
}

// IsDeviceAllowed checks if device is approved (for WebSocket gate)
func (s *RegisteredDeviceService) IsDeviceAllowed(machineCode string) bool {
	_, err := database.DB.RegisteredDevice.Query().
		Where(registereddevice.MachineCode(machineCode), registereddevice.Status("approved")).
		Only(context.Background())
	return err == nil
}

// HasPublicKey reports whether machineCode has a pinned public key on file.
// Devices registered before signing was introduced have none, so callers use
// this to fall back to the legacy unsigned check instead of rejecting them.
func (s *RegisteredDeviceService) HasPublicKey(machineCode string) bool {
	device, err := database.DB.RegisteredDevice.Query().
		Where(registereddevice.MachineCode(machineCode)).
		Select(registereddevice.FieldPublicKey).
		Only(context.Background())
	return err == nil && device.PublicKey != ""
}

// VerifySignature checks an Ed25519 signature over "machineCode|timestamp" against the public
// key pinned to machineCode. timestamp is a Unix-seconds value supplied by the caller and must
// fall within deviceSignatureSkew of server time, bounding how long a captured signature stays
// replayable. signatureB64 is the base64-standard-encoded 64-byte signature. host_id is
// deliberately not part of the signed message: not every device-authed route carries host_id as
// a query param, and the property being proven is "controls machine_code's private key," not
// any particular host_id.
func (s *RegisteredDeviceService) VerifySignature(machineCode string, timestamp int64, signatureB64 string) bool {
	device, err := database.DB.RegisteredDevice.Query().
		Where(registereddevice.MachineCode(machineCode)).
		Select(registereddevice.FieldPublicKey).
		Only(context.Background())
	if err != nil || device.PublicKey == "" {
		return false
	}

	skew := time.Since(time.Unix(timestamp, 0))
	if skew < 0 {
		skew = -skew
	}
	if skew > deviceSignatureSkew {
		return false
	}

	pubKeyBytes, err := base64.StdEncoding.DecodeString(device.PublicKey)
	if err != nil || len(pubKeyBytes) != ed25519.PublicKeySize {
		return false
	}

	sigBytes, err := base64.StdEncoding.DecodeString(signatureB64)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return false
	}

	message := []byte(fmt.Sprintf("%s|%d", machineCode, timestamp))
	return ed25519.Verify(ed25519.PublicKey(pubKeyBytes), message, sigBytes)
}

// GetFreePlayByMachineCode checks if the device's tenant has free_play enabled
func (s *RegisteredDeviceService) GetFreePlayByMachineCode(machineCode string) bool {
	device, err := database.DB.RegisteredDevice.Query().
		Where(registereddevice.MachineCode(machineCode), registereddevice.Status("approved")).
		WithTenant().
		Only(context.Background())
	if err != nil {
		return false
	}
	if device.Edges.Tenant == nil {
		return false
	}
	return device.Edges.Tenant.FreePlay == 1
}

// ListAll returns all registered devices with optional filters
func (s *RegisteredDeviceService) ListAll(search, statusFilter string) ([]*ent.RegisteredDevice, error) {
	query := database.DB.RegisteredDevice.Query().WithTenant()

	if search != "" {
		query = query.Where(registereddevice.Or(
			registereddevice.MachineCodeContains(search),
			registereddevice.DeviceNameContains(search),
			registereddevice.IPContains(search),
		))
	}

	if statusFilter != "" {
		query = query.Where(registereddevice.Status(statusFilter))
	}

	return query.Order(ent.Desc(registereddevice.FieldCreatedAt)).All(context.Background())
}

// Create creates a new registered device (manual add, status="approved")
func (s *RegisteredDeviceService) Create(machineCode, deviceName, remark string) (*ent.RegisteredDevice, error) {
	ctx := context.Background()
	if strings.TrimSpace(machineCode) == "" {
		return nil, errors.New("INVALID_MACHINE_CODE: machine_code cannot be empty")
	}

	count, err := database.DB.RegisteredDevice.Query().
		Where(registereddevice.MachineCode(machineCode)).
		Count(ctx)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, errors.New("DUPLICATE_MACHINE_CODE")
	}

	return database.DB.RegisteredDevice.Create().
		SetMachineCode(machineCode).
		SetDeviceName(deviceName).
		SetStatus("approved").
		SetRemark(remark).
		Save(ctx)
}

// Approve sets device status to "approved". Refuses devices with no pinned public key: approving
// one anyway would leave HasPublicKey's gate permanently open for that machine_code, since
// CheckOrRegister is the only place a key ever gets pinned, and an approved device stops hitting
// the pending-registration path devices normally renew their key through.
func (s *RegisteredDeviceService) Approve(id string) error {
	ctx := context.Background()
	device, err := database.DB.RegisteredDevice.Get(ctx, id)
	if ent.IsNotFound(err) {
		return errors.New("DEVICE_NOT_FOUND")
	}
	if err != nil {
		return err
	}
	if device.PublicKey == "" {
		return errors.New("PUBLIC_KEY_REQUIRED")
	}

	_, err = device.Update().SetStatus("approved").Save(ctx)
	return err
}

// Reject sets device status to "rejected"
func (s *RegisteredDeviceService) Reject(id string) error {
	_, err := database.DB.RegisteredDevice.UpdateOneID(id).SetStatus("rejected").Save(context.Background())
	if ent.IsNotFound(err) {
		return errors.New("DEVICE_NOT_FOUND")
	}
	return err
}

// Update updates device_name and remark
func (s *RegisteredDeviceService) Update(id string, deviceName *string, remark *string) error {
	ctx := context.Background()
	builder := database.DB.RegisteredDevice.UpdateOneID(id)
	if deviceName != nil {
		builder = builder.SetDeviceName(*deviceName)
	}
	if remark != nil {
		builder = builder.SetRemark(*remark)
	}
	_, err := builder.Save(ctx)
	if ent.IsNotFound(err) {
		return errors.New("DEVICE_NOT_FOUND")
	}
	return err
}

// Delete deletes a registered device
func (s *RegisteredDeviceService) Delete(id string) error {
	err := database.DB.RegisteredDevice.DeleteOneID(id).Exec(context.Background())
	if ent.IsNotFound(err) {
		return errors.New("DEVICE_NOT_FOUND")
	}
	return err
}

// GetByID retrieves a registered device by ID
func (s *RegisteredDeviceService) GetByID(id string) (*ent.RegisteredDevice, error) {
	device, err := database.DB.RegisteredDevice.Get(context.Background(), id)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return device, err
}

// GetDeviceName returns the configured device_name for a machine_code, or "" if unset/unknown
func (s *RegisteredDeviceService) GetDeviceName(machineCode string) string {
	device, err := database.DB.RegisteredDevice.Query().
		Where(registereddevice.MachineCode(machineCode)).
		Select(registereddevice.FieldDeviceName).
		Only(context.Background())
	if err != nil {
		return ""
	}
	return device.DeviceName
}

// GetDeviceNameMap returns a map of machine_code -> device_name for all registered devices
func (s *RegisteredDeviceService) GetDeviceNameMap() map[string]string {
	devices, _ := database.DB.RegisteredDevice.Query().
		Select(registereddevice.FieldMachineCode, registereddevice.FieldDeviceName).
		All(context.Background())
	result := make(map[string]string, len(devices))
	for _, d := range devices {
		if d.DeviceName != "" {
			result[d.MachineCode] = d.DeviceName
		}
	}
	return result
}

// GetTenantIDByMachineCode returns the tenant_id for a device identified by machine_code
func (s *RegisteredDeviceService) GetTenantIDByMachineCode(machineCode string) string {
	device, err := database.DB.RegisteredDevice.Query().
		Where(registereddevice.MachineCode(machineCode)).
		Select(registereddevice.FieldTenantID).
		Only(context.Background())
	if err != nil || device.TenantID == nil {
		return ""
	}
	return *device.TenantID
}

// GetMachineCodesByTenantID returns all machine_codes for devices assigned to a tenant
func (s *RegisteredDeviceService) GetMachineCodesByTenantID(tenantID string) []string {
	devices, _ := database.DB.RegisteredDevice.Query().
		Where(registereddevice.TenantID(tenantID), registereddevice.Status("approved")).
		Select(registereddevice.FieldMachineCode).
		All(context.Background())
	codes := make([]string, 0, len(devices))
	for _, d := range devices {
		codes = append(codes, d.MachineCode)
	}
	return codes
}

// AssignTenant assigns or unassigns a tenant to a device
func (s *RegisteredDeviceService) AssignTenant(deviceID string, tenantID *string) error {
	builder := database.DB.RegisteredDevice.UpdateOneID(deviceID)
	if tenantID == nil {
		builder = builder.ClearTenantID()
	} else {
		builder = builder.SetTenantID(*tenantID)
	}
	_, err := builder.Save(context.Background())
	if ent.IsNotFound(err) {
		return errors.New("DEVICE_NOT_FOUND")
	}
	return err
}

// UpdateSchedule updates the power schedule fields for a device and returns the updated device
func (s *RegisteredDeviceService) UpdateSchedule(id string, shutdownEnabled bool, shutdownTime string, poweronEnabled bool, poweronTime string) (*ent.RegisteredDevice, error) {
	ctx := context.Background()
	updated, err := database.DB.RegisteredDevice.UpdateOneID(id).
		SetShutdownEnabled(shutdownEnabled).
		SetShutdownTime(shutdownTime).
		SetPoweronEnabled(poweronEnabled).
		SetPoweronTime(poweronTime).
		Save(ctx)
	if ent.IsNotFound(err) {
		return nil, errors.New("DEVICE_NOT_FOUND")
	}
	return updated, err
}

// UpdateBypassCharge updates the bypass charge setting for a device
func (s *RegisteredDeviceService) UpdateBypassCharge(id string, enabled bool) (*ent.RegisteredDevice, error) {
	updated, err := database.DB.RegisteredDevice.UpdateOneID(id).
		SetBypassChargeEnabled(enabled).
		Save(context.Background())
	if ent.IsNotFound(err) {
		return nil, errors.New("DEVICE_NOT_FOUND")
	}
	return updated, err
}

// GetScheduleByMachineCode returns the power schedule for a device by machine code
func (s *RegisteredDeviceService) GetScheduleByMachineCode(machineCode string) *ent.RegisteredDevice {
	device, err := database.DB.RegisteredDevice.Query().
		Where(registereddevice.MachineCode(machineCode)).
		Select(
			registereddevice.FieldShutdownEnabled,
			registereddevice.FieldShutdownTime,
			registereddevice.FieldPoweronEnabled,
			registereddevice.FieldPoweronTime,
			registereddevice.FieldBypassChargeEnabled,
		).
		Only(context.Background())
	if err != nil {
		return nil
	}
	return device
}
