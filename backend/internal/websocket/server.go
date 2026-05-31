package websocket

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ebpf-profiler/profiler/backend/internal/models"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type Client struct {
	conn     *websocket.Conn
	send     chan []byte
	server   *Server
	clientID string
}

type Server struct {
	mu            sync.RWMutex
	clients       map[*Client]bool
	broadcast     chan []byte
	aggData       chan *models.AggregatedData
	stackData     chan *models.StackEvent
	lostData      chan *models.LostSamples
	anomalyData   chan *models.AnomalyResult
	stackSamples  map[string]uint64
	register      chan *Client
	unregister    chan *Client
	maxClients    int
}

func NewServer(maxClients int) *Server {
	return &Server{
		clients:      make(map[*Client]bool),
		broadcast:    make(chan []byte, 256),
		aggData:      make(chan *models.AggregatedData, 60),
		stackData:    make(chan *models.StackEvent, 1024),
		lostData:     make(chan *models.LostSamples, 16),
		anomalyData:  make(chan *models.AnomalyResult, 8),
		stackSamples: make(map[string]uint64),
		register:     make(chan *Client),
		unregister:   make(chan *Client),
		maxClients:   maxClients,
	}
}

func (s *Server) GetAggregatedDataChan() chan<- *models.AggregatedData {
	return s.aggData
}

func (s *Server) GetStackEventChan() chan<- *models.StackEvent {
	return s.stackData
}

func (s *Server) GetLostSamplesChan() chan<- *models.LostSamples {
	return s.lostData
}

func (s *Server) GetAnomalyResultChan() chan<- *models.AnomalyResult {
	return s.anomalyData
}

func (s *Server) Start(ctx context.Context) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case client := <-s.register:
			s.mu.Lock()
			if len(s.clients) < s.maxClients {
				s.clients[client] = true
				log.Printf("Client connected: %s", client.clientID)
			} else {
				log.Printf("Max clients reached, rejecting: %s", client.clientID)
				client.conn.Close()
			}
			s.mu.Unlock()

		case client := <-s.unregister:
			s.mu.Lock()
			if _, ok := s.clients[client]; ok {
				delete(s.clients, client)
				close(client.send)
				log.Printf("Client disconnected: %s", client.clientID)
			}
			s.mu.Unlock()

		case data := <-s.aggData:
			msg := models.WSMessage{
				Type: "aggregated_data",
				Data: data,
			}
			jsonData, err := json.Marshal(msg)
			if err == nil {
				s.broadcastMessage(jsonData)
			}

		case event := <-s.stackData:
			key := buildStackKey(event)
			s.stackSamples[key] += event.DurationNs

		case lost := <-s.lostData:
			msg := models.WSMessage{
				Type: "lost_samples",
				Data: lost,
			}
			jsonData, err := json.Marshal(msg)
			if err == nil {
				s.broadcastMessage(jsonData)
			}

		case anomaly := <-s.anomalyData:
			msg := models.WSMessage{
				Type: "anomaly_result",
				Data: anomaly,
			}
			jsonData, err := json.Marshal(msg)
			if err == nil {
				s.broadcastMessage(jsonData)
			}

		case <-ticker.C:
			if len(s.stackSamples) > 0 {
				msg := models.WSMessage{
					Type: "stack_samples",
					Data: s.stackSamples,
				}
				jsonData, err := json.Marshal(msg)
				if err == nil {
					s.broadcastMessage(jsonData)
				}
			}

		case message := <-s.broadcast:
			s.broadcastMessage(message)
		}
	}
}

func (s *Server) broadcastMessage(message []byte) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for client := range s.clients {
		select {
		case client.send <- message:
		default:
			close(client.send)
			delete(s.clients, client)
		}
	}
}

func (s *Server) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Failed to upgrade connection: %v", err)
		return
	}

	clientID := r.RemoteAddr
	client := &Client{
		conn:     conn,
		send:     make(chan []byte, 256),
		server:   s,
		clientID: clientID,
	}

	s.register <- client

	go client.readPump()
	go client.writePump()
}

func (c *Client) readPump() {
	defer func() {
		c.server.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(512 * 1024)
	c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}

		var msg models.WSMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			log.Printf("Failed to parse message: %v", err)
			continue
		}

		c.handleMessage(&msg)
	}
}

func (c *Client) handleMessage(msg *models.WSMessage) {
	switch msg.Type {
	case "ping":
		response := models.WSMessage{
			Type: "pong",
			Data: time.Now().Unix(),
		}
		jsonData, _ := json.Marshal(response)
		select {
		case c.send <- jsonData:
		default:
		}
	case "request_stack":
		response := models.WSMessage{
			Type: "stack_samples",
			Data: c.server.stackSamples,
		}
		jsonData, _ := json.Marshal(response)
		select {
		case c.send <- jsonData:
		default:
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(54 * time.Second)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				log.Printf("Write error: %v", err)
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func buildStackKey(event *models.StackEvent) string {
	key := make([]byte, 0, 256)
	key = append(key, event.Comm[:]...)
	key = append(key, '|')

	for i := 0; i < int(event.KernelStackLen) && i < models.MaxStackDepth; i++ {
		key = appendUint64(key, event.KernelStack[i])
		key = append(key, ',')
	}

	key = append(key, '|')

	for i := 0; i < int(event.UserStackLen) && i < models.MaxStackDepth; i++ {
		key = appendUint64(key, event.UserStack[i])
		key = append(key, ',')
	}

	return string(key)
}

func appendUint64(b []byte, v uint64) []byte {
	var buf [16]byte
	for i := 15; i >= 0; i-- {
		digit := v % 16
		if digit < 10 {
			buf[i] = byte('0' + digit)
		} else {
			buf[i] = byte('a' + digit - 10)
		}
		v /= 16
	}
	return append(b, buf[:]...)
}
