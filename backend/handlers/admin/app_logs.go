package admin

import (
	"context"
	"net/http"

	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/sessionapplog"

	"github.com/gin-gonic/gin"
)

type AppLogsHandler struct{}

func NewAppLogsHandler() *AppLogsHandler {
	return &AppLogsHandler{}
}

// GetSessionLogs returns all app logs for a given session, ordered by launched_at.
// GET /api/v1/admin/sessions/:id/logs
func (h *AppLogsHandler) GetSessionLogs(c *gin.Context) {
	sessionID := c.Param("id")

	logs, err := database.DB.SessionAppLog.Query().
		Where(sessionapplog.SessionID(sessionID)).
		Order(ent.Asc(sessionapplog.FieldLaunchedAt)).
		All(context.Background())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "Failed to query app logs",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    logs,
	})
}
