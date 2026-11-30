package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	authv1 "avtoplaneta/gen/auth/v1"
	"avtoplaneta/pkg/logger"
	"messaging-service/internal/domain"
)

func (h *Handler) getUsers(c *gin.Context) {
	ctx := c.Request.Context()
	if h.authClient != nil {
		grpcCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()

		resp, err := h.authClient.GetUsers(grpcCtx, &authv1.GetUsersRequest{})
		if err == nil {
			protoUsers := resp.GetUsers()
			users := make([]domain.User, len(protoUsers))
			for i, u := range protoUsers {
				users[i] = domain.User{
					ID:    u.GetId(),
					Name:  u.GetName(),
					Email: u.GetEmail(),
					Role:  u.GetRole(),
				}
			}
			c.JSON(http.StatusOK, gin.H{"users": users})
			return
		}
		slog.WarnContext(ctx, "Messaging getUsers: gRPC call failed, attempting HTTP fallback", logger.Err(err))
	}

	authURL := "http://auth-service:8083"
	if h.cfg != nil && h.cfg.AuthServiceURL != "" {
		authURL = strings.TrimRight(h.cfg.AuthServiceURL, "/")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, authURL+"/api/users", nil)
	if err != nil {
		slog.ErrorContext(ctx, "Messaging getUsers: Failed to create request", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create request"})
		return
	}

	req.Header.Set("Authorization", c.GetHeader("Authorization"))
	req.Header.Set("X-User-ID", c.GetHeader("X-User-ID"))

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		slog.ErrorContext(ctx, "Messaging getUsers: Failed to connect to auth-service", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to connect to auth-service"})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.WarnContext(ctx, "Messaging getUsers: Auth service returned error status", slog.Int("status_code", resp.StatusCode))
		c.JSON(resp.StatusCode, gin.H{"error": "Failed to fetch users"})
		return
	}

	var response struct {
		Users []domain.User `json:"users"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		slog.ErrorContext(ctx, "Messaging getUsers: Failed to parse response", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to parse response"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"users": response.Users})
}
