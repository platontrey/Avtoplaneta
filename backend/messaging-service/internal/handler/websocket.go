package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"avtoplaneta/pkg/authcontext"
	"avtoplaneta/pkg/logger"
)

func checkWebSocketOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}

	parsedOrigin, err := url.Parse(origin)
	if err != nil || parsedOrigin.Host == "" {
		return false
	}

	if strings.EqualFold(parsedOrigin.Host, r.Host) {
		return true
	}

	for _, rawEnv := range []string{os.Getenv("ALLOWED_ORIGINS"), os.Getenv("CORS_ALLOWED_ORIGIN")} {
		for _, allowed := range strings.Split(rawEnv, ",") {
			allowed = strings.TrimSpace(allowed)
			if allowed == "" {
				continue
			}
			if strings.EqualFold(allowed, origin) || strings.EqualFold(allowed, parsedOrigin.Host) {
				return true
			}
		}
	}

	if os.Getenv("NODE_ENV") != "production" {
		host := parsedOrigin.Hostname()
		if host == "localhost" || host == "127.0.0.1" {
			return true
		}
	}

	return false
}

var upgrader = websocket.Upgrader{
	CheckOrigin: checkWebSocketOrigin,
}

// Client представляет подключенного по WebSocket пользователя
type Client struct {
	UserID int64
	Conn   *websocket.Conn
	Send   chan []byte
}

// BroadcastMessage описывает сообщение для рассылки участникам диалога
type BroadcastMessage struct {
	Participants []int64     `json:"participants"`
	Payload      interface{} `json:"payload"`
}

// Hub управляет активными WebSocket-соединениями с поддержкой graceful shutdown
type Hub struct {
	clients    map[int64]map[*Client]bool
	broadcast  chan BroadcastMessage
	register   chan *Client
	unregister chan *Client
	done       chan struct{}
	closed     bool
	mu         sync.RWMutex
	wg         sync.WaitGroup
}

// NewHub создает новый WebSocket Hub
func NewHub() *Hub {
	return &Hub{
		clients:    make(map[int64]map[*Client]bool),
		broadcast:  make(chan BroadcastMessage, 1024),
		register:   make(chan *Client, 256),
		unregister: make(chan *Client, 256),
		done:       make(chan struct{}),
	}
}

// Run запускает цикл обработки событий WebSocket Hub до отмены ctx
func (h *Hub) Run(ctx context.Context) error {
	slog.InfoContext(ctx, "WebSocket Hub is running...")
	for {
		select {
		case <-ctx.Done():
			h.shutdown()
			return nil
		case client := <-h.register:
			h.registerClient(ctx, client)
		case client := <-h.unregister:
			h.unregisterClient(ctx, client)
		case msg := <-h.broadcast:
			h.broadcastMessage(ctx, msg)
		}
	}
}

// Broadcast отправляет сообщение в канал рассылки без блокировки
func (h *Hub) Broadcast(msg BroadcastMessage) bool {
	select {
	case h.broadcast <- msg:
		return true
	default:
		return false
	}
}

func (h *Hub) startClient(ctx context.Context, client *Client) bool {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		if client.Conn != nil {
			_ = client.Conn.Close()
		}
		return false
	}
	if _, ok := h.clients[client.UserID]; !ok {
		h.clients[client.UserID] = make(map[*Client]bool)
	}
	h.clients[client.UserID][client] = true
	h.wg.Go(func() { client.WritePump() })
	h.wg.Go(func() { client.ReadPump(h) })
	h.mu.Unlock()
	slog.InfoContext(ctx, "User connected via WebSocket", slog.Int64("user_id", client.UserID))
	return true
}

func (h *Hub) shutdown() {
	h.mu.Lock()
	if !h.closed {
		h.closed = true
		close(h.done)
		for userID, conns := range h.clients {
			for client := range conns {
				if client.Conn != nil {
					_ = client.Conn.Close()
				}
				close(client.Send)
			}
			delete(h.clients, userID)
		}
	}
	h.mu.Unlock()
	h.wg.Wait()
}

func (h *Hub) registerClient(ctx context.Context, client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		if client.Conn != nil {
			_ = client.Conn.Close()
		}
		return
	}
	if _, ok := h.clients[client.UserID]; !ok {
		h.clients[client.UserID] = make(map[*Client]bool)
	}
	h.clients[client.UserID][client] = true
	slog.InfoContext(ctx, "User connected via WebSocket", slog.Int64("user_id", client.UserID))
}

func (h *Hub) unregisterClient(ctx context.Context, client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	conns, ok := h.clients[client.UserID]
	if !ok {
		return
	}
	if _, ok := conns[client]; !ok {
		return
	}

	delete(conns, client)
	close(client.Send)
	if len(conns) == 0 {
		delete(h.clients, client.UserID)
	}
	slog.InfoContext(ctx, "User disconnected from WebSocket", slog.Int64("user_id", client.UserID))
}

func (h *Hub) broadcastMessage(ctx context.Context, msg BroadcastMessage) {
	payloadBytes, err := json.Marshal(msg.Payload)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to marshal broadcast message payload", logger.Err(err))
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	for _, userID := range msg.Participants {
		conns, ok := h.clients[userID]
		if !ok {
			continue
		}
		for client := range conns {
			sendClientPayload(client, payloadBytes)
		}
	}
}

func sendClientPayload(client *Client, payload []byte) {
	select {
	case client.Send <- payload:
	default:
		if client.Conn != nil {
			_ = client.Conn.Close()
		}
	}
}

// WritePump записывает исходящие сообщения в WebSocket-соединение клиента
func (c *Client) WritePump() {
	defer func() {
		if c.Conn != nil {
			_ = c.Conn.Close()
		}
	}()
	for message := range c.Send {
		w, err := c.Conn.NextWriter(websocket.TextMessage)
		if err != nil {
			return
		}
		if _, err := w.Write(message); err != nil {
			_ = w.Close()
			return
		}
		if err := w.Close(); err != nil {
			return
		}
	}
	_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
}

// ReadPump читает входящие сообщения от клиента и корректно отключает его при завершении
func (c *Client) ReadPump(hub *Hub) {
	defer func() {
		if hub != nil {
			select {
			case hub.unregister <- c:
			case <-hub.done:
			}
		}
		if c.Conn != nil {
			_ = c.Conn.Close()
		}
	}()
	for {
		if _, _, err := c.Conn.ReadMessage(); err != nil {
			break
		}
	}
}

func (h *Handler) serveWebSocket(c *gin.Context) {
	ctx := c.Request.Context()
	user, ok := authcontext.FromRequest(c.Request)
	if !ok || !user.IsAuthenticated() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	if queryUserID := strings.TrimSpace(c.Query("user_id")); queryUserID != "" {
		parsedID, err := strconv.ParseInt(queryUserID, 10, 64)
		if err != nil || parsedID <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
			return
		}
		if parsedID != user.ID {
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
			return
		}
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to upgrade HTTP connection to WebSocket", logger.Err(err))
		return
	}

	client := &Client{
		UserID: user.ID,
		Conn:   conn,
		Send:   make(chan []byte, 256),
	}

	if h.hub == nil {
		_ = conn.Close()
		return
	}

	h.hub.startClient(ctx, client)
}
