package game

import (
	"sync"
	"time"
)

type Unit struct {
	ID            uint64
	PlayerID      string
	X, Y          float64
	PrevX, PrevY  float64
	SightRadius   int
	Team          int
	IsDirty       bool
	LastMoveTime  time.Time
	VisionVersion uint64
}

type UnitManager struct {
	mu            sync.RWMutex
	units         map[uint64]*Unit
	nextID        uint64
	spatialGrid   *SpatialGrid
	dirtyUnits    map[uint64]bool
	visionCache   map[uint64]*VisionMask
	distanceCache map[int]*DistanceMap
	cacheVersion  uint64
}

func NewUnitManager(mapWidth, mapHeight int) *UnitManager {
	return &UnitManager{
		units:         make(map[uint64]*Unit),
		spatialGrid:   NewSpatialGrid(mapWidth, mapHeight, 16),
		dirtyUnits:    make(map[uint64]bool),
		visionCache:   make(map[uint64]*VisionMask),
		distanceCache: make(map[int]*DistanceMap),
	}
}

func (um *UnitManager) AddUnit(playerID string, x, y float64, sightRadius, team int) *Unit {
	um.mu.Lock()
	defer um.mu.Unlock()

	um.nextID++
	unit := &Unit{
		ID:            um.nextID,
		PlayerID:      playerID,
		X:             x,
		Y:             y,
		PrevX:         x,
		PrevY:         y,
		SightRadius:   sightRadius,
		Team:          team,
		IsDirty:       true,
		LastMoveTime:  time.Now(),
		VisionVersion: 0,
	}
	um.units[unit.ID] = unit
	um.spatialGrid.Insert(unit)
	um.dirtyUnits[unit.ID] = true

	return unit
}

func (um *UnitManager) RemoveUnit(unitID uint64) {
	um.mu.Lock()
	defer um.mu.Unlock()

	if unit, exists := um.units[unitID]; exists {
		um.spatialGrid.Remove(unitID)
		delete(um.units, unitID)
		delete(um.dirtyUnits, unitID)

		if mask, exists := um.visionCache[unitID]; exists {
			delete(um.visionCache, unitID)
		}
	}
}

func (um *UnitManager) GetUnit(unitID uint64) *Unit {
	um.mu.RLock()
	defer um.mu.RUnlock()
	return um.units[unitID]
}

func (um *UnitManager) MoveUnit(unitID uint64, x, y float64) {
	um.mu.Lock()
	defer um.mu.Unlock()

	if unit, exists := um.units[unitID]; exists {
		oldX := unit.X
		oldY := unit.Y

		unit.PrevX = oldX
		unit.PrevY = oldY
		unit.X = x
		unit.Y = y
		unit.IsDirty = true
		unit.LastMoveTime = time.Now()
		unit.VisionVersion++

		um.spatialGrid.Update(unit, oldX, oldY)
		um.dirtyUnits[unitID] = true

		if _, exists := um.visionCache[unitID]; exists {
			delete(um.visionCache, unitID)
		}
	}
}

func (um *UnitManager) GetUnitsByPlayer(playerID string) []*Unit {
	um.mu.RLock()
	defer um.mu.RUnlock()

	var result []*Unit
	for _, u := range um.units {
		if u.PlayerID == playerID {
			result = append(result, u)
		}
	}
	return result
}

func (um *UnitManager) GetAllUnits() []*Unit {
	um.mu.RLock()
	defer um.mu.RUnlock()

	result := make([]*Unit, 0, len(um.units))
	for _, u := range um.units {
		result = append(result, u)
	}
	return result
}

func (um *UnitManager) GetUnitsByTeam(team int) []*Unit {
	um.mu.RLock()
	defer um.mu.RUnlock()

	var result []*Unit
	for _, u := range um.units {
		if u.Team == team {
			result = append(result, u)
		}
	}
	return result
}

func (um *UnitManager) GetDirtyUnits() []*Unit {
	um.mu.RLock()
	defer um.mu.RUnlock()

	result := make([]*Unit, 0, len(um.dirtyUnits))
	for id := range um.dirtyUnits {
		if unit, exists := um.units[id]; exists {
			result = append(result, unit)
		}
	}
	return result
}

func (um *UnitManager) GetDirtyUnitsByTeam(team int) []*Unit {
	um.mu.RLock()
	defer um.mu.RUnlock()

	var result []*Unit
	for id := range um.dirtyUnits {
		if unit, exists := um.units[id]; exists && unit.Team == team {
			result = append(result, unit)
		}
	}
	return result
}

func (um *UnitManager) ClearDirty(unitID uint64) {
	um.mu.Lock()
	defer um.mu.Unlock()

	if unit, exists := um.units[unitID]; exists {
		unit.IsDirty = false
	}
	delete(um.dirtyUnits, unitID)
}

func (um *UnitManager) ClearAllDirty() {
	um.mu.Lock()
	defer um.mu.Unlock()

	for id := range um.dirtyUnits {
		if unit, exists := um.units[id]; exists {
			unit.IsDirty = false
		}
	}
	um.dirtyUnits = make(map[uint64]bool)
}

func (um *UnitManager) HasDirtyUnits() bool {
	um.mu.RLock()
	defer um.mu.RUnlock()
	return len(um.dirtyUnits) > 0
}

func (um *UnitManager) GetVisionCache(unitID uint64) (*VisionMask, bool) {
	um.mu.RLock()
	defer um.mu.RUnlock()

	mask, exists := um.visionCache[unitID]
	return mask, exists
}

func (um *UnitManager) SetVisionCache(unitID uint64, mask *VisionMask) {
	um.mu.Lock()
	defer um.mu.Unlock()

	if oldMask, exists := um.visionCache[unitID]; exists {
	}
	um.visionCache[unitID] = mask
}

func (um *UnitManager) InvalidateVisionCache(unitID uint64) {
	um.mu.Lock()
	defer um.mu.Unlock()

	if _, exists := um.visionCache[unitID]; exists {
		delete(um.visionCache, unitID)
	}
	um.dirtyUnits[unitID] = true
	if unit, exists := um.units[unitID]; exists {
		unit.IsDirty = true
	}
}

func (um *UnitManager) InvalidateVisionCacheForArea(cx, cy, radius int) {
	um.mu.Lock()
	defer um.mu.Unlock()

	units := um.spatialGrid.QueryRadius(cx, cy, radius)
	for _, u := range units {
		delete(um.visionCache, u.ID)
		um.dirtyUnits[u.ID] = true
		u.IsDirty = true
	}
}

func (um *UnitManager) GetSpatialGrid() *SpatialGrid {
	return um.spatialGrid
}

func (um *UnitManager) GetUnitsNear(cx, cy, radius int) []*Unit {
	return um.spatialGrid.QueryRadius(cx, cy, radius)
}

func (um *UnitManager) Count() int {
	um.mu.RLock()
	defer um.mu.RUnlock()
	return len(um.units)
}

func (um *UnitManager) DirtyCount() int {
	um.mu.RLock()
	defer um.mu.RUnlock()
	return len(um.dirtyUnits)
}

func (um *UnitManager) GetCacheStats() map[string]int {
	um.mu.RLock()
	defer um.mu.RUnlock()

	return map[string]int{
		"total_units":   len(um.units),
		"dirty_units":   len(um.dirtyUnits),
		"cached_vision": len(um.visionCache),
	}
}

func (um *UnitManager) GetDistanceCache(team int) (*DistanceMap, bool) {
	um.mu.RLock()
	defer um.mu.RUnlock()

	dm, exists := um.distanceCache[team]
	return dm, exists
}

func (um *UnitManager) SetDistanceCache(team int, dm *DistanceMap) {
	um.mu.Lock()
	defer um.mu.Unlock()

	um.distanceCache[team] = dm
}
