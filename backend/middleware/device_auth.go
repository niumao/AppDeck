package middleware

import (
	"net/http"
	"strconv"

	"appdeck/services"

	"github.com/gin-gonic/gin"
)

// DeviceAuthMiddleware rejects requests from unregistered devices.
// If the request carries a machine_code query parameter, the device must be
// approved in the registered_devices table. Requests without machine_code
// (e.g. H5 pages, WeChat callbacks) are not affected.
//
// Devices that have pinned a public key (see RegisteredDeviceService.CheckOrRegister)
// must additionally prove possession of the matching private key via the
// X-Device-Timestamp / X-Device-Signature headers (see verifyDeviceSignature below).
// Devices with no public key on file (registered before signing existed) fall back to
// the plain approved-status check, so existing kiosks keep working unsigned until
// they re-register with a key.
func DeviceAuthMiddleware() gin.HandlerFunc {
	deviceService := services.GetRegisteredDeviceService()

	return func(c *gin.Context) {
		machineCode := c.Query("machine_code")
		if machineCode == "" {
			c.Next()
			return
		}

		if !deviceService.IsDeviceAllowed(machineCode) {
			// Auto-register unknown devices as "pending" so they appear
			// in the admin panel for approval.
			hostID := c.Query("host_id")
			ip := c.ClientIP()
			deviceService.EnsurePendingRecord(machineCode, hostID, ip)

			c.JSON(http.StatusForbidden, gin.H{
				"code":    403,
				"message": "DEVICE_NOT_REGISTERED",
			})
			c.Abort()
			return
		}

		if deviceService.HasPublicKey(machineCode) && !verifyDeviceSignature(c, deviceService, machineCode) {
			c.JSON(http.StatusForbidden, gin.H{
				"code":    403,
				"message": "INVALID_DEVICE_SIGNATURE",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// verifyDeviceSignature reads the X-Device-Timestamp / X-Device-Signature headers and checks
// them against machineCode's pinned public key.
func verifyDeviceSignature(c *gin.Context, deviceService *services.RegisteredDeviceService, machineCode string) bool {
	timestampStr := c.GetHeader("X-Device-Timestamp")
	signature := c.GetHeader("X-Device-Signature")
	if timestampStr == "" || signature == "" {
		return false
	}

	timestamp, err := strconv.ParseInt(timestampStr, 10, 64)
	if err != nil {
		return false
	}

	return deviceService.VerifySignature(machineCode, timestamp, signature)
}
