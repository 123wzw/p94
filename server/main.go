package main

import (
	"log"
	"net/http"
	"time"

	"fogofwar/internal/game"
	"fogofwar/internal/network"
	"fogofwar/internal/storage"
)

const (
	mapWidth    = 100
	mapHeight   = 100
	tileSize    = 32
	serverAddr  = ":8080"
	saveInterval = 30 * time.Second
)

func main() {
	tileDB, err := storage.NewTileDBManager("data/map_data")
	if err != nil {
		log.Fatalf("Failed to initialize TileDB: %v", err)
	}
	defer tileDB.Close()

	if err := tileDB.InitMapSchema(mapWidth, mapHeight); err != nil {
		log.Fatalf("Failed to init map schema: %v", err)
	}

	gameMap := game.NewGameMap(mapWidth, mapHeight, tileSize)
	if err := tileDB.LoadMap(gameMap); err != nil {
		log.Printf("Warning: Failed to load map: %v, using default", err)
		gameMap.GenerateDefaultMap()
	}

	gameState := game.NewGameState(gameMap, tileDB)
	go gameState.StartPeriodicSave(saveInterval)

	hub := network.NewHub(gameState)
	go hub.Run()

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		network.ServeWebSocket(hub, w, r)
	})

	log.Printf("Server starting on %s, map size: %dx%d", serverAddr, mapWidth, mapHeight)
	log.Fatal(http.ListenAndServe(serverAddr, nil))
}
