package network

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"fogofwar/internal/game"
)

const (
	visionUpdateInterval = 100 * time.Millisecond
	writeWait            = 10 * time.Second
	pongWait          = 60 * time.Second
	pingPeriod        = (pongWait * 9) / 10
	maxMessageSize    = 81920
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type MessageType string

const (
	MsgTypeJoin          MessageType = "join"
	MsgTypeMoveUnit  MessageType = "move_unit"
	MsgTypeVision    MessageType = "vision_update"
	MsgTypeUnits     MessageType = "units_update"
	MsgTypeMapInfo   MessageType = "map_info"
	MsgTypePing      MessageType = "ping"
	MsgTypePong      MessageType = "pong"
	MsgTypeAddUnits  MessageType = "add_units"
)

type Message struct {
	Type    MessageType     `json:"type"`
	Payload interface{} `json:"payload"`
}

type JoinRequest struct {
	PlayerID string `json:"player_id"`
	Team     int    `json:"team"`
}

type MoveUnitRequest struct {
	UnitID uint64  `json:"unit_id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
}

type VisionUpdate struct {
	PlayerID  string `json:"player_id"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Explored  []byte `json:"explored"`
	Current   []byte `json:"current"`
	Distance  []byte `json:"distance"`
	Version   uint64 `json:"version"`
	Timestamp int64  `json:"timestamp"`
	IsFull    bool   `json:"is_full"`
}

type UnitInfo struct {
	ID     uint64  `json:"id"`
	Team   int     `json:"team"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	SightRadius int `json:"sight_radius"`
	Visible bool   `json:"visible"`
}

type UnitsUpdate struct {
	Units []UnitInfo `json:"units"`
}

type MapInfo struct {
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	TileSize int    `json:"tile_size"`
	Tiles    []byte `json:"tiles"`
}

type Hub struct {
	gameState *game.GameState
	clients    map[*Client]bool
	broadcast  chan []byte
	register   chan *Client
	unregister chan *Client
	mu         sync.RWMutex
}

func NewHub(gameState *game.GameState) *Hub {
	return &Hub{
		gameState:  gameState,
		clients:    make(map[*Client]bool),
		broadcast:  make(chan []byte, 256),
		register:   make(chan *Client),
		unregister: make(chan *Client),
	}
}

func (h *Hub) Run() {
	go h.visionUpdateLoop()
	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client] = true
			h.mu.Unlock()

			h.sendMapInfo(client)
		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
				h.gameState.RemovePlayer(client.playerID)
			}
			h.mu.Unlock()
		}
	}
}

func (h *Hub) visionUpdateLoop() {
	ticker := time.NewTicker(visionUpdateInterval)
	defer ticker.Stop()

	var lastVersion uint64

	for {
		select {
		case <-ticker.C:
			_, currentVersion := h.gameState.UpdateAllVision()
			dirtyPlayers := h.gameState.GetDirtyPlayers()

			if currentVersion != lastVersion {
				lastVersion = currentVersion
			}

			h.mu.RLock()
			for client := range h.clients {
				if dirtyPlayers[client.playerID] {
					h.sendVisionUpdate(client)
				}
				h.sendUnitsUpdate(client)
			}
			h.mu.RUnlock()
		}
	}
}

func (h *Hub) sendMapInfo(client *Client) {
	gm := h.gameState.GetGameMap()
	tiles := make([]byte, len(gm.Tiles))
	for i, t := range gm.Tiles {
		tiles[i] = byte(t.Type)
	}

	msg := Message{
		Type: MsgTypeMapInfo,
		Payload: MapInfo{
			Width:    gm.Width,
			Height:   gm.Height,
			TileSize: gm.TileSize,
			Tiles:    tiles,
		},
	}
	h.sendMessage(client, msg)
}

func (h *Hub) sendVisionUpdate(client *Client) {
	ps := h.gameState.GetPlayer(client.playerID)
	if ps == nil {
		return
	}

	var distBytes []byte
	if ps.DistanceMap != nil {
		distBytes = ps.DistanceMap.ToBytes()
	}

	msg := Message{
		Type: MsgTypeVision,
		Payload: VisionUpdate{
			PlayerID:  client.playerID,
			Width:     ps.CurrentVision.Width(),
			Height:    ps.CurrentVision.Height(),
			Explored:  ps.Explored.ToBytes(),
			Current:   ps.CurrentVision.ToBytes(),
			Distance:  distBytes,
			Version:   ps.VisionVersion,
			Timestamp: ps.LastUpdate.UnixNano(),
			IsFull:    ps.FullUpdateNeeded,
		},
	}
	h.sendMessage(client, msg)
}

func (h *Hub) sendUnitsUpdate(client *Client) {
	ps := h.gameState.GetPlayer(client.playerID)
	if ps == nil {
		return
	}

	allUnits := h.gameState.GetUnitManager().GetAllUnits()
	visibleUnits := make([]UnitInfo, 0, len(allUnits))

	for _, u := range allUnits {
		tileX := int(u.X)
		tileY := int(u.Y)

		visible := ps.CurrentVision.Get(tileX, tileY) || ps.Explored.Get(tileX, tileY)

		visibleUnits = append(visibleUnits, UnitInfo{
			ID:     u.ID,
			Team:   u.Team,
			X:      u.X,
			Y:      u.Y,
			SightRadius: u.SightRadius,
			Visible: visible,
		})
	}

	msg := Message{
		Type: MsgTypeUnits,
		Payload: UnitsUpdate{
			Units: visibleUnits,
		},
	}
	h.sendMessage(client, msg)
}

func (h *Hub) sendMessage(client *Client, msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		log.Printf("Error marshaling message: %v", err)
		return
	}

	select {
	case client.send <- data:
	default:
		h.mu.Lock()
		delete(h.clients, client)
		close(client.send)
		h.gameState.RemovePlayer(client.playerID)
		h.mu.Unlock()
	}
}

func ServeWebSocket(hub *Hub, w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	client := &Client{
		hub:  hub,
		conn: conn,
		send: make(chan []byte, 256),
	}

	go client.writePump()
	go client.readPump()
}
