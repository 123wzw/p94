package network

import (
	"encoding/json"
	"log"
	"time"

	"github.com/gorilla/websocket"
)

type Client struct {
	hub      *Hub
	conn     *websocket.Conn
	send     chan []byte
	playerID string
	team     int
}

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, rawMsg, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}

		var msg Message
		if err := json.Unmarshal(rawMsg, &msg); err != nil {
			log.Printf("Error unmarshaling message: %v", err)
			continue
		}

		c.handleMessage(&msg)
	}
}

func (c *Client) handleMessage(msg *Message) {
	switch msg.Type {
	case MsgTypeJoin:
		var req JoinRequest
		payloadBytes, _ := json.Marshal(msg.Payload)
		json.Unmarshal(payloadBytes, &req)

		c.playerID = req.PlayerID
		c.team = req.Team
		c.hub.gameState.AddPlayer(req.PlayerID, req.Team)
		c.hub.register <- c

		log.Printf("Player %s joined team %d", req.PlayerID, req.Team)

	case MsgTypeMoveUnit:
		var req MoveUnitRequest
		payloadBytes, _ := json.Marshal(msg.Payload)
		json.Unmarshal(payloadBytes, &req)

		if c.hub.gameState.MoveUnit(c.playerID, req.UnitID, req.X, req.Y) {
		}

	case MsgTypeAddUnits:
		var req struct {
			Count int `json:"count"`
		}
		payloadBytes, _ := json.Marshal(msg.Payload)
		json.Unmarshal(payloadBytes, &req)

		um := c.hub.gameState.GetUnitManager()
		for i := 0; i < req.Count; i++ {
			um.AddUnit(c.playerID,
				float64(10+(i%10)*2),
				float64(10+(i/10)*2),
				8,
				c.team,
			)
		}
		c.hub.gameState.MarkDirty(c.playerID)
		log.Printf("Added %d units for player %s, total: %d", req.Count, c.playerID, um.Count())

	case MsgTypePing:
		c.send <- mustMarshal(Message{Type: MsgTypePong, Payload: nil})
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func mustMarshal(v interface{}) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}
