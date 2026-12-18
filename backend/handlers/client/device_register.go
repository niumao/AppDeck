package client

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"regexp"
	"time"

	"appdeck/config"
	"appdeck/database"
	"appdeck/services"

	"github.com/gin-gonic/gin"
)

// machineCodePattern restricts machine_code to a safe, delimiter-free charset.
// It's embedded unescaped into ":"-delimited strings elsewhere (e.g.
// AuthService.processParametricBind's "bind:{machine_code}:{timestamp}" scene
// string), so a ':' in the value would corrupt that parse; this also matches
// the real-world shape of the value (Android ANDROID_ID or a hex/UUID
// fallback -- see DeviceIdentity.kt on the client).
var machineCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,255}$`)

type DeviceRegisterHandler struct {
	deviceService      *services.RegisteredDeviceService
	deviceStateService *services.DeviceStateService
	sessionService     *services.SessionService
	authService        *services.AuthService
}

func NewDeviceRegisterHandler(cfg *config.Config) *DeviceRegisterHandler {
	return &DeviceRegisterHandler{
		deviceService:      services.GetRegisteredDeviceService(),
		deviceStateService: services.GetDeviceStateService(),
		sessionService:     services.NewSessionService(),
		authService:        services.NewAuthService(cfg),
	}
}

// CheckRegistration handles GET /device/register (CLT_DEV_REGISTER)
func (h *DeviceRegisterHandler) CheckRegistration(c *gin.Context) {
	machineCode := c.Query("machine_code")
	// public_key is the device's base64 Ed25519 public key, submitted on every
	// registration attempt and pinned server-side on first sight (see CheckOrRegister).
	// Required: a device with no key can never be signature-checked later, so
	// it's rejected outright here, before CheckOrRegister ever sees it.
	publicKey := c.Query("public_key")

	pubKeyBytes, decodeErr := base64.StdEncoding.DecodeString(publicKey)
	if !machineCodePattern.MatchString(machineCode) || decodeErr != nil || len(pubKeyBytes) != ed25519.PublicKeySize {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "INVALID_REGISTRATION_PARAMS",
			"data":    nil,
		})
		return
	}

	// Get client IP
	ip := c.ClientIP()

	// Check or register device
	status, err := h.deviceService.CheckOrRegister(machineCode, ip, publicKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "Failed to check device registration",
			"data":    nil,
		})
		return
	}

	// Check free play status from tenant
	freePlay := false
	if status == "approved" {
		freePlay = h.deviceService.GetFreePlayByMachineCode(machineCode)
	}

	// Check if device has active session (for page reload recovery)
	var activeUser gin.H
	if status == "approved" {
		device, devErr := h.deviceStateService.GetDevice(machineCode)
		if devErr == nil && device.BoundUserID != "" && device.ActiveSessionID != "" {
			// Look up user info
			if user, err := database.DB.User.Get(c.Request.Context(), device.BoundUserID); err == nil {
				reconnData, reconErr := h.sessionService.GetSessionReconnectData(device.ActiveSessionID)
				if reconErr == nil {
					token, tokenErr := h.authService.GenerateToken(user)
					if tokenErr != nil {
						log.Printf("Error generating token for active user: %v", tokenErr)
					}
					activeUser = gin.H{
						"user": gin.H{
							"id":         user.ID,
							"nickname":   user.Nickname,
							"avatar_url": user.AvatarURL,
						},
						"token":             token,
						"session_id":        reconnData.SessionID,
						"remaining_seconds": reconnData.RemainingSeconds,
						"balance_cents":     reconnData.BalanceCents,
						"server_ts":         time.Now().Unix(),
					}
				}
			}
		}
	}

	responseData := gin.H{
		"status":      status,
		"free_play":   freePlay,
		"device_name": h.deviceService.GetDeviceName(machineCode),
	}
	if activeUser != nil {
		responseData["active_user"] = activeUser
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    responseData,
	})
}

type rotateKeyRequest struct {
	MachineCode  string `json:"machine_code"`
	NewPublicKey string `json:"new_public_key"`
	Timestamp    int64  `json:"timestamp"`
	Signature    string `json:"signature"`
}

// RotateKey handles POST /device/rotate-key (CLT_DEV_ROTATE_KEY).
//
// The client decides locally when to rotate (e.g. current key older than a day), but that
// judgment carries no weight server-side -- the only thing approving the swap is signature, an
// Ed25519 signature over "machine_code|new_public_key|timestamp" made with the OLD private key.
// See RegisteredDeviceService.RotatePublicKey for the verification and atomic, optimistically
// locked key swap.
func (h *DeviceRegisterHandler) RotateKey(c *gin.Context) {
	var req rotateKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "INVALID_REQUEST_BODY",
		})
		return
	}

	newKeyBytes, decodeErr := base64.StdEncoding.DecodeString(req.NewPublicKey)
	if !machineCodePattern.MatchString(req.MachineCode) || decodeErr != nil || len(newKeyBytes) != ed25519.PublicKeySize {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "INVALID_ROTATION_PARAMS",
		})
		return
	}

	err := h.deviceService.RotatePublicKey(req.MachineCode, req.NewPublicKey, req.Timestamp, req.Signature)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"message": "success",
		})
	case errors.Is(err, services.ErrRotationSignatureInvalid):
		c.JSON(http.StatusForbidden, gin.H{
			"code":    403,
			"message": "INVALID_ROTATION_SIGNATURE",
		})
	case errors.Is(err, services.ErrRotationConflict):
		c.JSON(http.StatusConflict, gin.H{
			"code":    409,
			"message": "KEY_ROTATION_CONFLICT",
		})
	case errors.Is(err, services.ErrDeviceKeyNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "DEVICE_NOT_FOUND",
		})
	default:
		log.Printf("Error rotating device key for %s: %v", req.MachineCode, err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "Failed to rotate device key",
		})
	}
}
