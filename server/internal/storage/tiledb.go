package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"fogofwar/internal/game"
)

type TileDBManager struct {
	basePath string
	mu       sync.RWMutex
	useTileDB bool
}

func NewTileDBManager(basePath string) (*TileDBManager, error) {
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	return &TileDBManager{
		basePath:  basePath,
		useTileDB: false,
	}, nil
}

func (tdb *TileDBManager) InitMapSchema(width, height int) error {
	tdb.mu.Lock()
	defer tdb.mu.Unlock()

	metaPath := filepath.Join(tdb.basePath, "map_meta.json")
	if _, err := os.Stat(metaPath); os.IsNotExist(err) {
		meta := map[string]interface{}{
			"width":  width,
			"height": height,
		}
		data, err := json.Marshal(meta)
		if err != nil {
			return err
		}
		return os.WriteFile(metaPath, data, 0644)
	}
	return nil
}

func (tdb *TileDBManager) SaveMap(gameMap *game.GameMap) error {
	tdb.mu.Lock()
	defer tdb.mu.Unlock()

	path := filepath.Join(tdb.basePath, "map_tiles.dat")
	data := make([]byte, len(gameMap.Tiles))
	for i, tile := range gameMap.Tiles {
		data[i] = byte(tile.Type)
	}
	return os.WriteFile(path, data, 0644)
}

func (tdb *TileDBManager) LoadMap(gameMap *game.GameMap) error {
	tdb.mu.RLock()
	defer tdb.mu.RUnlock()

	path := filepath.Join(tdb.basePath, "map_tiles.dat")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	if len(data) != len(gameMap.Tiles) {
		return errors.New("map data size mismatch")
	}

	for i, b := range data {
		gameMap.Tiles[i].Type = int(b)
		switch int(b) {
		case game.TileTypeWater, game.TileTypeRock:
			gameMap.Tiles[i].Walkable = false
			gameMap.Tiles[i].SightBlock = int(b) == game.TileTypeRock
		case game.TileTypeForest:
			gameMap.Tiles[i].Walkable = true
			gameMap.Tiles[i].SightBlock = true
		default:
			gameMap.Tiles[i].Walkable = true
			gameMap.Tiles[i].SightBlock = false
		}
	}
	return nil
}

func (tdb *TileDBManager) SaveExplored(playerID string, mask *game.VisionMask) error {
	tdb.mu.Lock()
	defer tdb.mu.Unlock()

	playerDir := filepath.Join(tdb.basePath, "players")
	if err := os.MkdirAll(playerDir, 0755); err != nil {
		return err
	}

	path := filepath.Join(playerDir, fmt.Sprintf("%s_explored.dat", playerID))
	bitsData := make([]uint64, len(mask.Bits()))
	copy(bitsData, mask.Bits())

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	return encoder.Encode(map[string]interface{}{
		"width":  mask.Width(),
		"height": mask.Height(),
		"bits":   bitsData,
	})
}

func (tdb *TileDBManager) LoadExplored(playerID string, mask *game.VisionMask) error {
	tdb.mu.RLock()
	defer tdb.mu.RUnlock()

	path := filepath.Join(tdb.basePath, "players", fmt.Sprintf("%s_explored.dat", playerID))
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var saved struct {
		Width  int      `json:"width"`
		Height int      `json:"height"`
		Bits   []uint64 `json:"bits"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}

	if saved.Width != mask.Width() || saved.Height != mask.Height() {
		return errors.New("explored data size mismatch")
	}

	mask.SetBits(saved.Bits)
	return nil
}

func (tdb *TileDBManager) Close() error {
	tdb.mu.Lock()
	defer tdb.mu.Unlock()
	return nil
}

func (vm *game.VisionMask) Bits() []uint64 {
	return vm.bits
}

func (vm *game.VisionMask) Width() int {
	return vm.width
}

func (vm *game.VisionMask) Height() int {
	return vm.height
}

func (vm *game.VisionMask) SetBits(bits []uint64) {
	if len(bits) <= len(vm.bits) {
		copy(vm.bits, bits)
	}
}
