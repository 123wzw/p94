package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"fogofwar/internal/game"
)

type Message struct {
	Type    string      `json:"type"`
	Payload interface{} `json:"payload"`
}

type Client struct {
	id       int
	conn     *websocket.Conn
	team     int
	unitIDs  []uint64
	mu       sync.Mutex
}

func NewClient(id int, serverURL string, team int) (*Client, error) {
	u := url.URL{Scheme: "ws", Host: serverURL, Path: "/ws"}
	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		return nil, err
	}

	client := &Client{
		id:      id,
		conn:    conn,
		team:    team,
		unitIDs: make([]uint64, 0),
	}

	joinMsg := Message{
		Type: "join",
		Payload: map[string]interface{}{
			"player_id": fmt.Sprintf("stress_player_%d", id),
			"team":      team,
		},
	}
	if err := conn.WriteJSON(joinMsg); err != nil {
		conn.Close()
		return nil, err
	}

	return client, nil
}

func (c *Client) Close() {
	c.conn.Close()
}

func (c *Client) AddUnits(count int) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	msg := Message{
		Type: "add_units",
		Payload: map[string]interface{}{
			"count": count,
		},
	}
	return c.conn.WriteJSON(msg)
}

func (c *Client) MoveRandomUnit(mapWidth, mapHeight int) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.unitIDs) == 0 {
		return nil
	}

	unitID := c.unitIDs[rand.Intn(len(c.unitIDs))]
	x := rand.Float64() * float64(mapWidth-10) + 5
	y := rand.Float64() * float64(mapHeight-10) + 5

	msg := Message{
		Type: "move_unit",
		Payload: map[string]interface{}{
			"unit_id": unitID,
			"x":       x,
			"y":       y,
		},
	}
	return c.conn.WriteJSON(msg)
}

func (c *Client) ReadLoop(stats *Stats) {
	defer c.Close()

	for {
		_, msg, err := c.conn.ReadMessage()
		if err != nil {
			stats.AddError()
			return
		}

		var message Message
		if err := json.Unmarshal(msg, &message); err != nil {
			continue
		}

		switch message.Type {
		case "vision_update":
			stats.AddVisionUpdate()
		case "units_update":
			stats.AddUnitsUpdate()
			payloadBytes, _ := json.Marshal(message.Payload)
			var units struct {
				Units []struct {
					ID uint64 `json:"id"`
				} `json:"units"`
			}
			json.Unmarshal(payloadBytes, &units)
			c.mu.Lock()
			for _, u := range units.Units {
				c.unitIDs = append(c.unitIDs, u.ID)
			}
			c.mu.Unlock()
		case "map_info":
			stats.AddMapInfo()
		}
	}
}

type Stats struct {
	mu              sync.Mutex
	visionUpdates   int
	unitsUpdates    int
	mapInfos        int
	errors          int
	startTime       time.Time
}

func NewStats() *Stats {
	return &Stats{
		startTime: time.Now(),
	}
}

func (s *Stats) AddVisionUpdate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.visionUpdates++
}

func (s *Stats) AddUnitsUpdate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unitsUpdates++
}

func (s *Stats) AddMapInfo() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mapInfos++
}

func (s *Stats) AddError() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errors++
}

func (s *Stats) Print() {
	s.mu.Lock()
	defer s.mu.Unlock()

	elapsed := time.Since(s.startTime).Seconds()
	fmt.Printf("\n=== Stress Test Stats (%.1fs elapsed) ===\n", elapsed)
	fmt.Printf("Vision updates: %d (%.1f/sec)\n", s.visionUpdates, float64(s.visionUpdates)/elapsed)
	fmt.Printf("Units updates: %d (%.1f/sec)\n", s.unitsUpdates, float64(s.unitsUpdates)/elapsed)
	fmt.Printf("Map infos: %d\n", s.mapInfos)
	fmt.Printf("Errors: %d\n", s.errors)
	fmt.Printf("=====================================\n")
}

func main() {
	serverAddr := flag.String("server", "localhost:8080", "Server address")
	numClients := flag.Int("clients", 1, "Number of clients")
	unitsPerClient := flag.Int("units", 200, "Units per client")
	moveInterval := flag.Duration("move-interval", 500*time.Millisecond, "Interval between random moves")
	duration := flag.Duration("duration", 60*time.Second, "Test duration")
	mapWidth := flag.Int("map-width", 100, "Map width")
	mapHeight := flag.Int("map-height", 100, "Map height")
	flag.Parse()

	fmt.Printf("Starting stress test with %d clients, %d units each...\n", *numClients, *unitsPerClient)
	fmt.Printf("Server: %s, Duration: %v\n", *serverAddr, *duration)

	rand.Seed(time.Now().UnixNano())

	stats := NewStats()
	clients := make([]*Client, 0, *numClients)

	for i := 0; i < *numClients; i++ {
		team := 1 + (i % 2)
		client, err := NewClient(i, *serverAddr, team)
		if err != nil {
			log.Printf("Failed to create client %d: %v", i, err)
			continue
		}
		clients = append(clients, client)
		go client.ReadLoop(stats)

		if err := client.AddUnits(*unitsPerClient); err != nil {
			log.Printf("Failed to add units for client %d: %v", i, err)
		}

		time.Sleep(100 * time.Millisecond)
	}

	fmt.Printf("Connected %d clients\n", len(clients))

	moveTicker := time.NewTicker(*moveInterval)
	statsTicker := time.NewTicker(5 * time.Second)
	timeout := time.After(*duration)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	running := true
	for running {
		select {
		case <-moveTicker.C:
			for _, client := range clients {
				go func(c *Client) {
					if err := c.MoveRandomUnit(*mapWidth, *mapHeight); err != nil {
						stats.AddError()
					}
				}(client)
			}
		case <-statsTicker.C:
			stats.Print()
		case <-timeout:
			fmt.Println("\nTest duration reached, stopping...")
			running = false
		case <-sigChan:
			fmt.Println("\nReceived signal, stopping...")
			running = false
		}
	}

	moveTicker.Stop()
	statsTicker.Stop()

	for _, client := range clients {
		client.Close()
	}

	stats.Print()
	fmt.Println("Stress test completed!")
}
