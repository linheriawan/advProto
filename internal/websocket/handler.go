package websocket

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
	"github.com/linheriawan/aksara-advproto/internal/auth"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		// TODO: Implement proper CORS checking
		return true
	},
}

// Handler manages WebSocket connections
type Handler struct {
	authenticator *auth.Authenticator
	connections   map[*websocket.Conn]*Client
	mu            sync.RWMutex
}

// Client represents a WebSocket client
type Client struct {
	conn   *websocket.Conn
	claims *auth.Claims
	send   chan []byte
}

// Message represents a WebSocket message
type Message struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// NewHandler creates a new WebSocket handler
func NewHandler(authenticator *auth.Authenticator) *Handler {
	return &Handler{
		authenticator: authenticator,
		connections:   make(map[*websocket.Conn]*Client),
	}
}

// HandleConnection handles WebSocket connections
func (h *Handler) HandleConnection(w http.ResponseWriter, r *http.Request) {
	// Validate JWT token
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Error(w, "Missing token", http.StatusUnauthorized)
		return
	}

	claims, err := h.authenticator.ValidateToken(token)
	if err != nil {
		http.Error(w, "Invalid token", http.StatusUnauthorized)
		return
	}

	// Upgrade connection
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	// Create client
	client := &Client{
		conn:   conn,
		claims: claims,
		send:   make(chan []byte, 256),
	}

	// Register client
	h.mu.Lock()
	h.connections[conn] = client
	h.mu.Unlock()

	log.Printf("Client connected: %s", claims.Email)

	// Handle messages
	go h.handleWrite(client)
	h.handleRead(client)

	// Cleanup
	h.mu.Lock()
	delete(h.connections, conn)
	h.mu.Unlock()
	close(client.send)

	log.Printf("Client disconnected: %s", claims.Email)
}

// handleRead handles incoming messages from client
func (h *Handler) handleRead(client *Client) {
	for {
		var msg Message
		err := client.conn.ReadJSON(&msg)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("Read error: %v", err)
			}
			break
		}

		// Handle message based on type
		switch msg.Type {
		case "subscribe":
			h.handleSubscribe(client, msg.Payload)
		case "unsubscribe":
			h.handleUnsubscribe(client, msg.Payload)
		case "ping":
			h.handlePing(client)
		default:
			log.Printf("Unknown message type: %s", msg.Type)
		}
	}
}

// handleWrite handles outgoing messages to client
func (h *Handler) handleWrite(client *Client) {
	for message := range client.send {
		err := client.conn.WriteMessage(websocket.TextMessage, message)
		if err != nil {
			log.Printf("Write error: %v", err)
			break
		}
	}
}

// handleSubscribe handles subscription requests
func (h *Handler) handleSubscribe(client *Client, payload json.RawMessage) {
	// TODO: Implement subscription logic in Phase 6
	response := Message{
		Type:    "subscribed",
		Payload: payload,
	}

	data, _ := json.Marshal(response)
	client.send <- data
}

// handleUnsubscribe handles unsubscription requests
func (h *Handler) handleUnsubscribe(client *Client, payload json.RawMessage) {
	// TODO: Implement unsubscription logic in Phase 6
	response := Message{
		Type:    "unsubscribed",
		Payload: payload,
	}

	data, _ := json.Marshal(response)
	client.send <- data
}

// handlePing handles ping messages
func (h *Handler) handlePing(client *Client) {
	response := Message{
		Type:    "pong",
		Payload: nil,
	}

	data, _ := json.Marshal(response)
	client.send <- data
}

// Broadcast sends a message to all connected clients
func (h *Handler) Broadcast(message []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for _, client := range h.connections {
		select {
		case client.send <- message:
		default:
			// Client buffer is full, skip
			log.Printf("Skipping client, buffer full")
		}
	}
}
