package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/moonlighthost"
	"appdeck/ent/systemconfig"
)

type MoonlightHostService struct{}

var moonlightHostServiceInstance *MoonlightHostService

// NewMoonlightHostService returns the singleton moonlight host service instance
func NewMoonlightHostService() *MoonlightHostService {
	if moonlightHostServiceInstance == nil {
		moonlightHostServiceInstance = &MoonlightHostService{}
	}
	return moonlightHostServiceInstance
}

// GetMoonlightHostService returns the singleton instance
func GetMoonlightHostService() *MoonlightHostService {
	return NewMoonlightHostService()
}

// ListAll returns all moonlight hosts
func (s *MoonlightHostService) ListAll() ([]*ent.MoonlightHost, error) {
	return database.DB.MoonlightHost.Query().
		Order(ent.Asc(moonlighthost.FieldCreatedAt)).
		All(context.Background())
}

// Create creates a new moonlight host
func (s *MoonlightHostService) Create(host string, port int, sunshineUser, sunshinePass string) (*ent.MoonlightHost, error) {
	ctx := context.Background()
	if err := s.validateHost(host); err != nil {
		return nil, err
	}

	if port < 0 || port > 65535 {
		return nil, errors.New("INVALID_PORT: port must be between 0 and 65535")
	}

	count, err := database.DB.MoonlightHost.Query().
		Where(moonlighthost.Host(host), moonlighthost.Port(port)).
		Count(ctx)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, errors.New("DUPLICATE_HOST_PORT")
	}

	return database.DB.MoonlightHost.Create().
		SetHost(host).
		SetPort(port).
		SetEnabled(true).
		SetPaired(false).
		SetSunshineUser(sunshineUser).
		SetSunshinePass(sunshinePass).
		Save(ctx)
}

// Update updates an existing moonlight host
func (s *MoonlightHostService) Update(id string, host *string, port *int, enabled *bool, sunshineUser *string, sunshinePass *string) error {
	ctx := context.Background()
	existingHost, err := database.DB.MoonlightHost.Get(ctx, id)
	if err != nil {
		if ent.IsNotFound(err) {
			return errors.New("HOST_NOT_FOUND")
		}
		return err
	}

	if existingHost.OccupiedByDeviceID != nil && (host != nil || port != nil) {
		return errors.New("HOST_OCCUPIED")
	}

	builder := existingHost.Update()
	changed := false

	if host != nil {
		if err := s.validateHost(*host); err != nil {
			return err
		}

		checkPort := existingHost.Port
		if port != nil {
			checkPort = *port
		}

		count, err := database.DB.MoonlightHost.Query().
			Where(moonlighthost.Host(*host), moonlighthost.Port(checkPort), moonlighthost.IDNEQ(id)).
			Count(ctx)
		if err != nil {
			return err
		}
		if count > 0 {
			return errors.New("DUPLICATE_HOST_PORT")
		}

		builder = builder.SetHost(*host)
		changed = true
	}

	if port != nil {
		if *port < 0 || *port > 65535 {
			return errors.New("INVALID_PORT: port must be between 0 and 65535")
		}

		checkHost := existingHost.Host
		if host != nil {
			checkHost = *host
		}

		count, err := database.DB.MoonlightHost.Query().
			Where(moonlighthost.Host(checkHost), moonlighthost.Port(*port), moonlighthost.IDNEQ(id)).
			Count(ctx)
		if err != nil {
			return err
		}
		if count > 0 {
			return errors.New("DUPLICATE_HOST_PORT")
		}

		builder = builder.SetPort(*port)
		changed = true
	}

	if enabled != nil {
		builder = builder.SetEnabled(*enabled)
		changed = true
	}
	if sunshineUser != nil {
		builder = builder.SetSunshineUser(*sunshineUser)
		changed = true
	}
	if sunshinePass != nil {
		builder = builder.SetSunshinePass(*sunshinePass)
		changed = true
	}

	if changed {
		if _, err := builder.Save(ctx); err != nil {
			return err
		}
	}

	return nil
}

// Delete deletes a moonlight host
func (s *MoonlightHostService) Delete(id string) error {
	ctx := context.Background()
	host, err := database.DB.MoonlightHost.Get(ctx, id)
	if err != nil {
		if ent.IsNotFound(err) {
			return errors.New("HOST_NOT_FOUND")
		}
		return err
	}

	if host.OccupiedByDeviceID != nil {
		return errors.New("HOST_OCCUPIED")
	}

	return database.DB.MoonlightHost.DeleteOneID(id).Exec(ctx)
}

// GetByID retrieves a moonlight host by ID
func (s *MoonlightHostService) GetByID(id string) (*ent.MoonlightHost, error) {
	host, err := database.DB.MoonlightHost.Get(context.Background(), id)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return host, err
}

// AcquireHost atomically acquires an available host for a device
func (s *MoonlightHostService) AcquireHost(deviceID string) (*ent.MoonlightHost, error) {
	ctx := context.Background()
	return ent.WithTxResult(ctx, database.DB, func(tx *ent.Tx) (*ent.MoonlightHost, error) {
		// Check if device already has a host
		existingHost, err := tx.MoonlightHost.Query().
			Where(moonlighthost.OccupiedByDeviceID(deviceID)).
			Only(ctx)
		if err == nil {
			return existingHost, nil
		}
		if !ent.IsNotFound(err) {
			return nil, err
		}

		// Find an available host with row-level locking
		host, err := tx.MoonlightHost.Query().
			Where(moonlighthost.Enabled(true), moonlighthost.OccupiedByDeviceIDIsNil()).
			Order(ent.Asc(moonlighthost.FieldCreatedAt)).
			ForUpdate().
			First(ctx)
		if err != nil {
			if ent.IsNotFound(err) {
				return nil, errors.New("NO_AVAILABLE_HOSTS")
			}
			return nil, err
		}

		// Mark host as occupied
		now := time.Now()
		return host.Update().
			SetOccupiedByDeviceID(deviceID).
			SetOccupiedAt(now).
			Save(ctx)
	})
}

// ReleaseHost releases a host occupied by a device
func (s *MoonlightHostService) ReleaseHost(deviceID string) error {
	// Idempotent: update WHERE occupied_by_device_id = deviceID
	_, err := database.DB.MoonlightHost.Update().
		Where(moonlighthost.OccupiedByDeviceID(deviceID)).
		ClearOccupiedByDeviceID().
		ClearOccupiedAt().
		Save(context.Background())

	// Success even if no rows were affected (idempotent)
	return err
}

// GetAssignedHost retrieves the host assigned to a device
func (s *MoonlightHostService) GetAssignedHost(deviceID string) (*ent.MoonlightHost, error) {
	host, err := database.DB.MoonlightHost.Query().
		Where(moonlighthost.OccupiedByDeviceID(deviceID)).
		Only(context.Background())
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return host, err
}

// ForceRelease admin force releases a host by host ID
func (s *MoonlightHostService) ForceRelease(id string) error {
	n, err := database.DB.MoonlightHost.Update().
		Where(moonlighthost.ID(id)).
		ClearOccupiedByDeviceID().
		ClearOccupiedAt().
		Save(context.Background())
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("HOST_NOT_FOUND")
	}
	return nil
}

// MarkPaired marks a host as paired or unpaired
func (s *MoonlightHostService) MarkPaired(id string, paired bool) error {
	n, err := database.DB.MoonlightHost.Update().
		Where(moonlighthost.ID(id)).
		SetPaired(paired).
		Save(context.Background())
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("HOST_NOT_FOUND")
	}
	return nil
}

// GetByIDWithCredentials retrieves a moonlight host by ID including credentials
func (s *MoonlightHostService) GetByIDWithCredentials(id string) (*ent.MoonlightHost, error) {
	host, err := database.DB.MoonlightHost.Get(context.Background(), id)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return host, err
}

// ReleaseStaleHosts releases hosts that have been occupied for too long
func (s *MoonlightHostService) ReleaseStaleHosts(timeout time.Duration) error {
	cutoff := time.Now().Add(-timeout)

	n, err := database.DB.MoonlightHost.Update().
		Where(moonlighthost.OccupiedAtNotNil(), moonlighthost.OccupiedAtLT(cutoff)).
		ClearOccupiedByDeviceID().
		ClearOccupiedAt().
		Save(context.Background())
	if err != nil {
		return err
	}

	if n > 0 {
		fmt.Printf("Released %d stale moonlight hosts\n", n)
	}

	return nil
}

// MigrateFromSystemConfig migrates old system_config moonlight_host/port to moonlight_hosts table
func (s *MoonlightHostService) MigrateFromSystemConfig() error {
	ctx := context.Background()
	count, err := database.DB.MoonlightHost.Query().Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		// Already migrated, skip
		return nil
	}

	hostConfig, err := database.DB.SystemConfig.Query().Where(systemconfig.Key("moonlight_host")).Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			// No old config, nothing to migrate
			return nil
		}
		return err
	}

	portConfig, err := database.DB.SystemConfig.Query().Where(systemconfig.Key("moonlight_port")).Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}

	// Parse port value
	port := 0
	if portConfig != nil && portConfig.Value != "" {
		parsedPort, err := strconv.Atoi(portConfig.Value)
		if err == nil && parsedPort > 0 && parsedPort <= 65535 {
			port = parsedPort
		}
	}

	if _, err := database.DB.MoonlightHost.Create().
		SetHost(hostConfig.Value).
		SetPort(port).
		SetEnabled(true).
		Save(ctx); err != nil {
		return err
	}

	// Delete old system_config entries
	database.DB.SystemConfig.Delete().Where(systemconfig.Key("moonlight_host")).Exec(ctx)
	database.DB.SystemConfig.Delete().Where(systemconfig.Key("moonlight_port")).Exec(ctx)

	fmt.Println("Migrated moonlight_host/port from system_config to moonlight_hosts table")
	return nil
}

// validateHost validates the host format
func (s *MoonlightHostService) validateHost(value string) error {
	// Check non-empty
	if strings.TrimSpace(value) == "" {
		return errors.New("INVALID_HOST: value cannot be empty")
	}

	// Check max length
	if len(value) > 255 {
		return errors.New("INVALID_HOST: value exceeds 255 characters")
	}

	// Check for protocol prefix
	if strings.HasPrefix(strings.ToLower(value), "http://") ||
		strings.HasPrefix(strings.ToLower(value), "https://") {
		return errors.New("INVALID_HOST: protocol prefix not allowed")
	}

	// Check for trailing slash
	if strings.HasSuffix(value, "/") {
		return errors.New("INVALID_HOST: trailing slash not allowed")
	}

	// Check if it's a valid IPv4 or hostname
	if !s.isValidIPv4(value) && !s.isValidHostname(value) {
		return errors.New("INVALID_HOST: must be a valid IPv4 address or hostname")
	}

	return nil
}

// isValidIPv4 checks if a string is a valid IPv4 address
func (s *MoonlightHostService) isValidIPv4(value string) bool {
	ipv4Pattern := regexp.MustCompile(`^(\d{1,3}\.){3}\d{1,3}$`)
	if !ipv4Pattern.MatchString(value) {
		return false
	}

	parts := strings.Split(value, ".")
	for _, part := range parts {
		num, err := strconv.Atoi(part)
		if err != nil || num < 0 || num > 255 {
			return false
		}
	}

	return true
}

// isValidHostname checks if a string is a valid hostname
func (s *MoonlightHostService) isValidHostname(value string) bool {
	hostnamePattern := regexp.MustCompile(`^[a-zA-Z0-9.-]+$`)
	if !hostnamePattern.MatchString(value) {
		return false
	}

	if strings.Contains(value, "..") ||
		strings.HasPrefix(value, ".") ||
		strings.HasPrefix(value, "-") ||
		strings.HasSuffix(value, ".") ||
		strings.HasSuffix(value, "-") {
		return false
	}

	return true
}
