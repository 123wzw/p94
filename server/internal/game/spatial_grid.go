package game

import (
	"math"
	"sync"
)

type SpatialGrid struct {
	mu          sync.RWMutex
	cellSize    int
	mapWidth    int
	mapHeight   int
	gridWidth   int
	gridHeight  int
	cells       []map[uint64]*Unit
	unitToCell  map[uint64]int
}

func NewSpatialGrid(mapWidth, mapHeight, cellSize int) *SpatialGrid {
	if cellSize <= 0 {
		cellSize = 16
	}

	gridWidth := (mapWidth + cellSize - 1) / cellSize
	gridHeight := (mapHeight + cellSize - 1) / cellSize

	sg := &SpatialGrid{
		cellSize:   cellSize,
		mapWidth:   mapWidth,
		mapHeight:  mapHeight,
		gridWidth:  gridWidth,
		gridHeight: gridHeight,
		cells:      make([]map[uint64]*Unit, gridWidth*gridHeight),
		unitToCell: make(map[uint64]int),
	}

	for i := range sg.cells {
		sg.cells[i] = make(map[uint64]*Unit)
	}

	return sg
}

func (sg *SpatialGrid) getCellIndex(x, y int) int {
	cellX := x / sg.cellSize
	cellY := y / sg.cellSize

	if cellX < 0 {
		cellX = 0
	}
	if cellX >= sg.gridWidth {
		cellX = sg.gridWidth - 1
	}
	if cellY < 0 {
		cellY = 0
	}
	if cellY >= sg.gridHeight {
		cellY = sg.gridHeight - 1
	}

	return cellY*sg.gridWidth + cellX
}

func (sg *SpatialGrid) Insert(unit *Unit) {
	sg.mu.Lock()
	defer sg.mu.Unlock()

	cellIdx := sg.getCellIndex(int(math.Floor(unit.X)), int(math.Floor(unit.Y)))
	sg.cells[cellIdx][unit.ID] = unit
	sg.unitToCell[unit.ID] = cellIdx
}

func (sg *SpatialGrid) Remove(unitID uint64) {
	sg.mu.Lock()
	defer sg.mu.Unlock()

	if cellIdx, exists := sg.unitToCell[unitID]; exists {
		delete(sg.cells[cellIdx], unitID)
		delete(sg.unitToCell, unitID)
	}
}

func (sg *SpatialGrid) Update(unit *Unit, oldX, oldY float64) {
	sg.mu.Lock()
	defer sg.mu.Unlock()

	oldCellIdx := sg.getCellIndex(int(math.Floor(oldX)), int(math.Floor(oldY)))
	newCellIdx := sg.getCellIndex(int(math.Floor(unit.X)), int(math.Floor(unit.Y)))

	if oldCellIdx != newCellIdx {
		delete(sg.cells[oldCellIdx], unit.ID)
		sg.cells[newCellIdx][unit.ID] = unit
		sg.unitToCell[unit.ID] = newCellIdx
	}
}

func (sg *SpatialGrid) QueryRect(minX, minY, maxX, maxY int) []*Unit {
	sg.mu.RLock()
	defer sg.mu.RUnlock()

	minCellX := minX / sg.cellSize
	minCellY := minY / sg.cellSize
	maxCellX := maxX / sg.cellSize
	maxCellY := maxY / sg.cellSize

	if minCellX < 0 {
		minCellX = 0
	}
	if minCellY < 0 {
		minCellY = 0
	}
	if maxCellX >= sg.gridWidth {
		maxCellX = sg.gridWidth - 1
	}
	if maxCellY >= sg.gridHeight {
		maxCellY = sg.gridHeight - 1
	}

	var result []*Unit
	seen := make(map[uint64]bool)

	for cy := minCellY; cy <= maxCellY; cy++ {
		for cx := minCellX; cx <= maxCellX; cx++ {
			cellIdx := cy*sg.gridWidth + cx
			for _, unit := range sg.cells[cellIdx] {
				if !seen[unit.ID] {
					ux := int(math.Floor(unit.X))
					uy := int(math.Floor(unit.Y))
					if ux >= minX && ux <= maxX && uy >= minY && uy <= maxY {
						seen[unit.ID] = true
						result = append(result, unit)
					}
				}
			}
		}
	}

	return result
}

func (sg *SpatialGrid) QueryRadius(cx, cy, radius int) []*Unit {
	minX := cx - radius
	minY := cy - radius
	maxX := cx + radius
	maxY := cy + radius

	units := sg.QueryRect(minX, minY, maxX, maxY)

	radiusSq := radius * radius
	var result []*Unit

	for _, u := range units {
		ux := int(math.Floor(u.X)) - cx
		uy := int(math.Floor(u.Y)) - cy
		distSq := ux*ux + uy*uy
		if distSq <= radiusSq {
			result = append(result, u)
		}
	}

	return result
}

func (sg *SpatialGrid) GetUnitsInCell(cellX, cellY int) []*Unit {
	sg.mu.RLock()
	defer sg.mu.RUnlock()

	if cellX < 0 || cellX >= sg.gridWidth || cellY < 0 || cellY >= sg.gridHeight {
		return nil
	}

	cellIdx := cellY*sg.gridWidth + cellX
	result := make([]*Unit, 0, len(sg.cells[cellIdx]))
	for _, u := range sg.cells[cellIdx] {
		result = append(result, u)
	}
	return result
}

func (sg *SpatialGrid) Clear() {
	sg.mu.Lock()
	defer sg.mu.Unlock()

	for i := range sg.cells {
		sg.cells[i] = make(map[uint64]*Unit)
	}
	sg.unitToCell = make(map[uint64]int)
}

func (sg *SpatialGrid) GetGridStats() map[string]int {
	sg.mu.RLock()
	defer sg.mu.RUnlock()

	totalUnits := 0
	maxUnitsInCell := 0
	nonEmptyCells := 0

	for _, cell := range sg.cells {
		l := len(cell)
		totalUnits += l
		if l > 0 {
			nonEmptyCells++
		}
		if l > maxUnitsInCell {
			maxUnitsInCell = l
		}
	}

	return map[string]int{
		"total_units":     totalUnits,
		"grid_cells":      len(sg.cells),
		"non_empty_cells": nonEmptyCells,
		"max_in_cell":     maxUnitsInCell,
		"cell_size":       sg.cellSize,
	}
}
