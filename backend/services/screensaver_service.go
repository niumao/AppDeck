package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/registereddevice"
	"appdeck/ent/screensavervideo"
	"appdeck/ent/setting"
	"appdeck/ent/tenantscreensaver"

	"github.com/google/uuid"
)

type ScreensaverService struct{}

var screensaverServiceInstance *ScreensaverService

// NewScreensaverService returns the singleton screensaver service instance
func NewScreensaverService() *ScreensaverService {
	if screensaverServiceInstance == nil {
		screensaverServiceInstance = &ScreensaverService{}
	}
	return screensaverServiceInstance
}

// GetScreensaverService returns the singleton instance
func GetScreensaverService() *ScreensaverService {
	return NewScreensaverService()
}

// InitializeDefaults ensures default screensaver settings exist in database
func (s *ScreensaverService) InitializeDefaults() error {
	// Check and create default enabled setting
	st, err := s.GetSetting("screensaver_enabled")
	if err != nil {
		return err
	}
	if st == nil {
		if err := s.SetSetting("screensaver_enabled", "false"); err != nil {
			return err
		}
	}

	// Check and create default timeout setting
	st, err = s.GetSetting("screensaver_timeout")
	if err != nil {
		return err
	}
	if st == nil {
		if err := s.SetSetting("screensaver_timeout", "5"); err != nil {
			return err
		}
	}

	return nil
}

// GetSetting retrieves a setting by key
func (s *ScreensaverService) GetSetting(key string) (*ent.Setting, error) {
	st, err := database.DB.Setting.Query().Where(setting.Key(key)).Only(context.Background())
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, nil // Return nil for not found (not an error)
		}
		return nil, err
	}
	return st, nil
}

// SetSetting creates or updates a setting
func (s *ScreensaverService) SetSetting(key, value string) error {
	ctx := context.Background()
	st, err := database.DB.Setting.Query().Where(setting.Key(key)).Only(ctx)

	if err != nil {
		if ent.IsNotFound(err) {
			_, err := database.DB.Setting.Create().SetKey(key).SetValue(value).Save(ctx)
			return err
		}
		return err
	}

	_, err = st.Update().SetValue(value).Save(ctx)
	return err
}

// GetEnabled retrieves the screensaver enabled status (default: false)
func (s *ScreensaverService) GetEnabled() bool {
	st, err := s.GetSetting("screensaver_enabled")
	if err != nil || st == nil {
		return false // Default: disabled
	}

	return st.Value == "true" || st.Value == "1"
}

// SetEnabled sets the screensaver enabled status
func (s *ScreensaverService) SetEnabled(enabled bool) error {
	value := "false"
	if enabled {
		value = "true"
	}
	return s.SetSetting("screensaver_enabled", value)
}

// GetTimeout retrieves the screensaver timeout in minutes (default: 5)
func (s *ScreensaverService) GetTimeout() int {
	st, err := s.GetSetting("screensaver_timeout")
	if err != nil || st == nil {
		return 5 // Default: 5 minutes
	}

	timeout, err := strconv.Atoi(st.Value)
	if err != nil || timeout < 1 || timeout > 60 {
		return 5 // Fallback to default if invalid
	}

	return timeout
}

// SetTimeout sets the screensaver timeout in minutes (1-60)
func (s *ScreensaverService) SetTimeout(timeout int) error {
	if timeout < 1 || timeout > 60 {
		return errors.New("timeout must be between 1 and 60 minutes")
	}
	return s.SetSetting("screensaver_timeout", strconv.Itoa(timeout))
}

// GetVideoHash retrieves the SHA256 hash of the current screensaver video
func (s *ScreensaverService) GetVideoHash() (string, error) {
	st, err := s.GetSetting("screensaver_video_hash")
	if err != nil {
		return "", err
	}
	if st == nil {
		return "", nil // No video uploaded yet
	}
	return st.Value, nil
}

// SetVideoHash stores the SHA256 hash of the screensaver video
func (s *ScreensaverService) SetVideoHash(hash string) error {
	return s.SetSetting("screensaver_video_hash", hash)
}

// SaveVideo saves the uploaded video file and returns its SHA256 hash
func (s *ScreensaverService) SaveVideo(uploadDir string, fileData io.Reader, contentType string) (string, error) {
	// Create upload directory if it doesn't exist
	videoDir := filepath.Join(uploadDir, "screensaver")
	if err := os.MkdirAll(videoDir, 0755); err != nil {
		return "", err
	}

	// Determine file extension from content type
	ext := ".mp4"
	if contentType == "video/x-matroska" {
		ext = ".mkv"
	}

	// Save file to disk
	videoPath := filepath.Join(videoDir, "video"+ext)

	// Remove old video files (both .mp4 and .mkv)
	os.Remove(filepath.Join(videoDir, "video.mp4"))
	os.Remove(filepath.Join(videoDir, "video.mkv"))

	outFile, err := os.Create(videoPath)
	if err != nil {
		return "", err
	}
	defer outFile.Close()

	// Copy data and compute SHA256 hash simultaneously
	hash := sha256.New()
	multiWriter := io.MultiWriter(outFile, hash)

	if _, err := io.Copy(multiWriter, fileData); err != nil {
		os.Remove(videoPath) // Cleanup on failure
		return "", err
	}

	// Get hash as hex string
	hashBytes := hash.Sum(nil)
	hashString := hex.EncodeToString(hashBytes)

	// Store hash and content type in database
	if err := s.SetVideoHash(hashString); err != nil {
		return "", err
	}
	if err := s.SetSetting("screensaver_video_type", contentType); err != nil {
		return "", err
	}

	return hashString, nil
}

// GetVideoContentType retrieves the content type of the uploaded video
func (s *ScreensaverService) GetVideoContentType() string {
	st, err := s.GetSetting("screensaver_video_type")
	if err != nil || st == nil {
		return "video/mp4" // Default
	}
	return st.Value
}

// GetVideoPath returns the path to the screensaver video file
func (s *ScreensaverService) GetVideoPath(uploadDir string) (string, string) {
	videoDir := filepath.Join(uploadDir, "screensaver")

	// Check for .mp4 first
	mp4Path := filepath.Join(videoDir, "video.mp4")
	if _, err := os.Stat(mp4Path); err == nil {
		return mp4Path, "video/mp4"
	}

	// Check for .mkv
	mkvPath := filepath.Join(videoDir, "video.mkv")
	if _, err := os.Stat(mkvPath); err == nil {
		return mkvPath, "video/x-matroska"
	}

	// Return mp4 path as default (even if doesn't exist)
	return mp4Path, "video/mp4"
}

// HasVideo checks if a screensaver video exists
func (s *ScreensaverService) HasVideo(uploadDir string) bool {
	videoPath, _ := s.GetVideoPath(uploadDir)
	_, err := os.Stat(videoPath)
	return err == nil
}

// SaveVideoToLibrary saves an uploaded video to the library and returns the model
func (s *ScreensaverService) SaveVideoToLibrary(iconsDir string, fileData io.Reader, originalName, contentType string) (*ent.ScreensaverVideo, error) {
	// Determine file extension from content type
	ext := ".mp4"
	if contentType == "video/x-matroska" {
		ext = ".mkv"
	}

	// Generate UUID for filename
	videoID := uuid.New().String()
	filename := videoID + ext

	// Create directory if needed
	videoDir := filepath.Join(iconsDir, "screensaver")
	if err := os.MkdirAll(videoDir, 0755); err != nil {
		return nil, err
	}

	// Save file to disk
	videoPath := filepath.Join(videoDir, filename)
	outFile, err := os.Create(videoPath)
	if err != nil {
		return nil, err
	}
	defer outFile.Close()

	// Compute SHA256 hash while writing
	hash := sha256.New()
	multiWriter := io.MultiWriter(outFile, hash)

	written, err := io.Copy(multiWriter, fileData)
	if err != nil {
		os.Remove(videoPath) // Cleanup on failure
		return nil, err
	}

	hashBytes := hash.Sum(nil)
	hashString := hex.EncodeToString(hashBytes)

	video, err := database.DB.ScreensaverVideo.Create().
		SetID(videoID).
		SetFilename(filename).
		SetOriginalName(originalName).
		SetContentType(contentType).
		SetSize(written).
		SetHash(hashString).
		Save(context.Background())
	if err != nil {
		os.Remove(videoPath) // Cleanup on failure
		return nil, err
	}

	return video, nil
}

// ListVideos returns all screensaver videos ordered by creation date
func (s *ScreensaverService) ListVideos() ([]*ent.ScreensaverVideo, error) {
	return database.DB.ScreensaverVideo.Query().
		Order(ent.Desc(screensavervideo.FieldCreatedAt)).
		All(context.Background())
}

// GetVideoByID retrieves a video by ID
func (s *ScreensaverService) GetVideoByID(id string) (*ent.ScreensaverVideo, error) {
	video, err := database.DB.ScreensaverVideo.Get(context.Background(), id)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return video, err
}

// DeleteVideo deletes a video from the library
func (s *ScreensaverService) DeleteVideo(id string, iconsDir string) error {
	ctx := context.Background()
	// Check if video is the global default
	defaultID, err := s.GetDefaultVideoID()
	if err != nil {
		return err
	}
	if defaultID == id {
		return fmt.Errorf("cannot delete: video is set as global default")
	}

	// Check if any TenantScreensaver references this video
	count, err := database.DB.TenantScreensaver.Query().Where(tenantscreensaver.VideoID(id)).Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("cannot delete: video is assigned to %d tenant(s)", count)
	}

	// Get the video record to find the filename
	video, err := s.GetVideoByID(id)
	if err != nil {
		return err
	}
	if video == nil {
		return fmt.Errorf("video not found")
	}

	// Delete file from disk
	videoPath := filepath.Join(iconsDir, "screensaver", video.Filename)
	if err := os.Remove(videoPath); err != nil && !os.IsNotExist(err) {
		return err
	}

	// Delete DB record
	return database.DB.ScreensaverVideo.DeleteOneID(id).Exec(ctx)
}

// GetVideoFilePath returns the full path to a video file
func (s *ScreensaverService) GetVideoFilePath(video *ent.ScreensaverVideo, iconsDir string) string {
	return filepath.Join(iconsDir, "screensaver", video.Filename)
}

// GetDefaultVideoID returns the ID of the global default video
func (s *ScreensaverService) GetDefaultVideoID() (string, error) {
	st, err := s.GetSetting("screensaver_default_video_id")
	if err != nil {
		return "", err
	}
	if st == nil {
		return "", nil
	}
	return st.Value, nil
}

// SetDefaultVideoID sets the global default video
func (s *ScreensaverService) SetDefaultVideoID(videoID string) error {
	// Verify video exists
	video, err := s.GetVideoByID(videoID)
	if err != nil {
		return err
	}
	if video == nil {
		return fmt.Errorf("video not found")
	}

	return s.SetSetting("screensaver_default_video_id", videoID)
}

// ListTenantScreensavers returns all tenant screensaver configs
func (s *ScreensaverService) ListTenantScreensavers() ([]*ent.TenantScreensaver, error) {
	return database.DB.TenantScreensaver.Query().
		WithTenant().
		WithVideo().
		Order(ent.Desc(tenantscreensaver.FieldCreatedAt)).
		All(context.Background())
}

// GetTenantScreensaver retrieves a tenant's screensaver config
func (s *ScreensaverService) GetTenantScreensaver(tenantID string) (*ent.TenantScreensaver, error) {
	cfg, err := database.DB.TenantScreensaver.Query().
		Where(tenantscreensaver.TenantID(tenantID)).
		WithTenant().
		WithVideo().
		Only(context.Background())
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return cfg, nil
}

// SetTenantScreensaver creates or updates a tenant screensaver config
func (s *ScreensaverService) SetTenantScreensaver(tenantID, videoID, startDate, endDate, startTime, endTime string) error {
	ctx := context.Background()
	// Verify video exists
	video, err := s.GetVideoByID(videoID)
	if err != nil {
		return err
	}
	if video == nil {
		return fmt.Errorf("video not found")
	}

	// Try to find existing config
	existing, err := database.DB.TenantScreensaver.Query().Where(tenantscreensaver.TenantID(tenantID)).Only(ctx)
	if err == nil {
		_, err := existing.Update().
			SetVideoID(videoID).
			SetStartDate(startDate).
			SetEndDate(endDate).
			SetStartTime(startTime).
			SetEndTime(endTime).
			Save(ctx)
		return err
	}
	if !ent.IsNotFound(err) {
		return err
	}

	// Create new
	_, err = database.DB.TenantScreensaver.Create().
		SetTenantID(tenantID).
		SetVideoID(videoID).
		SetStartDate(startDate).
		SetEndDate(endDate).
		SetStartTime(startTime).
		SetEndTime(endTime).
		Save(ctx)
	return err
}

// DeleteTenantScreensaver deletes a tenant screensaver config
func (s *ScreensaverService) DeleteTenantScreensaver(tenantID string) error {
	_, err := database.DB.TenantScreensaver.Delete().
		Where(tenantscreensaver.TenantID(tenantID)).
		Exec(context.Background())
	return err
}

// GetClientScreensaverConfig builds the screensaver config for a specific client
func (s *ScreensaverService) GetClientScreensaverConfig(machineCode string) map[string]interface{} {
	result := make(map[string]interface{})

	// Get global settings
	result["enabled"] = s.GetEnabled()
	result["timeout"] = s.GetTimeout()
	result["has_video"] = false // backward compat

	// Get default video
	defaultVideoID, _ := s.GetDefaultVideoID()
	var defaultVideoHash string
	if defaultVideoID != "" {
		if video, _ := s.GetVideoByID(defaultVideoID); video != nil {
			defaultVideoHash = video.Hash
			result["has_video"] = true
		}
	}

	result["default_video_id"] = defaultVideoID
	result["default_video_hash"] = defaultVideoHash
	result["video_hash"] = defaultVideoHash // backward compat

	// Look up device and tenant
	device, err := database.DB.RegisteredDevice.Query().
		Where(registereddevice.MachineCode(machineCode), registereddevice.Status("approved")).
		Only(context.Background())
	if err == nil && device.TenantID != nil {
		// Get tenant screensaver config
		tenantConfig, _ := s.GetTenantScreensaver(*device.TenantID)
		if tenantConfig != nil {
			result["tenant_video_id"] = tenantConfig.VideoID
			if tenantConfig.Edges.Video != nil {
				result["tenant_video_hash"] = tenantConfig.Edges.Video.Hash
			}
			result["start_date"] = tenantConfig.StartDate
			result["end_date"] = tenantConfig.EndDate
			result["start_time"] = tenantConfig.StartTime
			result["end_time"] = tenantConfig.EndTime
		}
	}

	return result
}
