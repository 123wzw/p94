package game

import (
	"sync"
	"sync/atomic"
	"time"

	"fogofwar/internal/storage"
)

type PlayerState struct {
	PlayerID         string
	Team             int
	Explored         *VisionMask
	CurrentVision    *VisionMask
	DistanceMap      *DistanceMap
	LastUpdate       time.Time
	VisionVersion    uint64
	FullUpdateNeeded bool
}

type GameState struct {
	mu           sync.RWMutex
	gameMap      *GameMap
	unitManager  *UnitManager
	visionEngine *VisionEngine
	storage      *storage.TileDBManager
	players      map[string]*PlayerState
	dirtyPlayers map[string]bool
	globalVersion uint64
	forceFullUpdateCounter int
}

func NewGameState(gameMap *GameMap, tileDB *storage.TileDBManager) *GameState {
	unitManager := NewUnitManager(gameMap.Width, gameMap.Height)
	gs := &GameState{
		gameMap:      gameMap,
		unitManager:  unitManager,
		visionEngine: NewVisionEngine(gameMap, unitManager),
		storage:      tileDB,
		players:      make(map[string]*PlayerState),
		dirtyPlayers: make(map[string]bool),
	}
	return gs
}

func (gs *GameState) AddPlayer(playerID string, team int) *PlayerState {
	gs.mu.Lock()
	defer gs.mu.Unlock()

	if ps, exists := gs.players[playerID]; exists {
		ps.FullUpdateNeeded = true
		return ps
	}

	explored := NewVisionMask(gs.gameMap.Width, gs.gameMap.Height)
	if err := gs.storage.LoadExplored(playerID, explored); err != nil {
	}

	ps := &PlayerState{
		PlayerID:         playerID,
		Team:             team,
		Explored:         explored,
		CurrentVision:    NewVisionMask(gs.gameMap.Width, gs.gameMap.Height),
		DistanceMap:      NewDistanceMap(gs.gameMap.Width, gs.gameMap.Height),
		LastUpdate:       time.Now(),
		VisionVersion:    0,
		FullUpdateNeeded: true,
	}
	gs.players[playerID] = ps
	gs.dirtyPlayers[playerID] = true

	for i := 0; i < 10; i++ {
		gs.unitManager.AddUnit(playerID,
			float64(10+i*2),
			float64(10+i),
			8,
			team,
		)
	}

	return ps
}

func (gs *GameState) RemovePlayer(playerID string) {
	gs.mu.Lock()
	defer gs.mu.Unlock()

	units := gs.unitManager.GetUnitsByPlayer(playerID)
	for _, u := range units {
		gs.unitManager.RemoveUnit(u.ID)
	}

	delete(gs.players, playerID)
	gs.dirtyPlayers[playerID] = true
}

func (gs *GameState) GetPlayer(playerID string) *PlayerState {
	gs.mu.RLock()
	defer gs.mu.RUnlock()
	return gs.players[playerID]
}

func (gs *GameState) UpdateAllVision() (map[string]*PlayerState, uint64) {
	gs.mu.Lock()
	defer gs.mu.Unlock()

	gs.forceFullUpdateCounter++
	useIncremental := true

	if gs.forceFullUpdateCounter%600 == 0 {
		useIncremental = false
		gs.forceFullUpdateCounter = 0
	}

	if !gs.unitManager.HasDirtyUnits() {
		useIncremental = false
	}

	teamVisions := make(map[int]*TeamVisionResult)
	var firstErr error

	for _, ps := range gs.players {
		if _, exists := teamVisions[ps.Team]; !exists {
			result, err := gs.visionEngine.CalculateTeamVision(ps.Team, useIncremental)
			if err != nil {
				firstErr = err
				result, _ = gs.visionEngine.CalculateTeamVision(ps.Team, false)
			}
			teamVisions[ps.Team] = result
		}
	}

	atomic.AddUint64(&gs.globalVersion, 1)
	currentVersion := atomic.LoadUint64(&gs.globalVersion)

	for _, ps := range gs.players {
		if teamResult, exists := teamVisions[ps.Team]; exists {
			oldVision := ps.CurrentVision.Clone()

			ps.CurrentVision.Clear()
			ps.CurrentVision.Merge(teamResult.TotalMask)

			if teamResult.DistanceMap != nil {
				ps.DistanceMap = teamResult.DistanceMap
			}

			changed := !ps.FullUpdateNeeded
			if changed {
				changed = !masksEqual(oldVision, ps.CurrentVision)
			}

			if changed || ps.FullUpdateNeeded {
				ps.Explored.Merge(ps.CurrentVision)
				ps.LastUpdate = time.Now()
				ps.VisionVersion = currentVersion
				ps.FullUpdateNeeded = false
				gs.dirtyPlayers[ps.PlayerID] = true
			}
		}
	}

	gs.unitManager.ClearAllDirty()

	if gs.forceFullUpdateCounter%120 == 0 {
		go gs.visionEngine.ClearLOSCache()
	}

	result := make(map[string]*PlayerState, len(gs.players))
	for pid, ps := range gs.players {
		result[pid] = ps
	}

	_ = firstErr
	return result, currentVersion
}

func masksEqual(a, b *VisionMask) bool {
	if len(a.bits) != len(b.bits) {
		return false
	}
	for i := range a.bits {
		if a.bits[i] != b.bits[i] {
			return false
		}
	}
	return true
}

func (gs *GameState) GetUnitManager() *UnitManager {
	return gs.unitManager
}

func (gs *GameState) GetGameMap() *GameMap {
	return gs.gameMap
}

func (gs *GameState) MarkDirty(playerID string) {
	gs.mu.Lock()
	defer gs.mu.Unlock()
	gs.dirtyPlayers[playerID] = true
}

func (gs *GameState) GetDirtyPlayers() map[string]bool {
	gs.mu.Lock()
	defer gs.mu.Unlock()
	dirty := make(map[string]bool, len(gs.dirtyPlayers))
	for pid := range gs.dirtyPlayers {
		dirty[pid] = true
	}
	gs.dirtyPlayers = make(map[string]bool)
	return dirty
}

func (gs *GameState) SaveAllExplored() error {
	gs.mu.RLock()
	defer gs.mu.RUnlock()

	for playerID, ps := range gs.players {
		if err := gs.storage.SaveExplored(playerID, ps.Explored); err != nil {
			return err
		}
	}
	return nil
}

func (gs *GameState) StartPeriodicSave(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		if err := gs.SaveAllExplored(); err != nil {
		}
	}
}

func (gs *GameState) MoveUnit(playerID string, unitID uint64, x, y float64) bool {
	unit := gs.unitManager.GetUnit(unitID)
	if unit == nil || unit.PlayerID != playerID {
		return false
	}

	tileX := int(x)
	tileY := int(y)
	if !gs.gameMap.IsWalkable(tileX, tileY) {
		return false
	}

	gs.unitManager.MoveUnit(unitID, x, y)

	ps := gs.players[playerID]
	if ps != nil {
		ps.FullUpdateNeeded = false
	}

	gs.MarkDirty(playerID)
	return true
}

func (gs *GameState) GetGlobalVersion() uint64 {
	return atomic.LoadUint64(&gs.globalVersion)
}

func (gs *GameState) GetPerformanceStats() map[string]interface{} {
	gs.mu.RLock()
	defer gs.mu.RUnlock()

	visionStats := gs.visionEngine.GetStats()
	cacheStats := gs.unitManager.GetCacheStats()
	gridStats := gs.unitManager.GetSpatialGrid().GetGridStats()

	teamCount := make(map[int]int)
	for _, ps := range gs.players {
		teamCount[ps.Team]++
	}

	return map[string]interface{}{
		"players":        len(gs.players),
		"teams":          teamCount,
		"global_version": gs.GetGlobalVersion(),
		"vision_engine":  visionStats,
		"cache":          cacheStats,
		"spatial_grid":   gridStats,
	}
}
