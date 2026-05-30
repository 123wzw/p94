package game

import (
	"fmt"
	"math/rand"
	"testing"
	"time"
)

func BenchmarkVisionCalculation(b *testing.B) {
	mapWidth := 100
	mapHeight := 100
	unitCount := 200

	gameMap := NewGameMap(mapWidth, mapHeight, 32)
	gameMap.GenerateDefaultMap()

	unitManager := NewUnitManager(mapWidth, mapHeight)
	for i := 0; i < unitCount; i++ {
		x := float64(10 + (i%20)*4)
		y := float64(10 + (i/20)*4)
		unitManager.AddUnit("test_player", x, y, 8, 1)
	}

	visionEngine := NewVisionEngine(gameMap, unitManager)

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		start := time.Now()
		teamVision, err := visionEngine.CalculateTeamVision(1, false)
		elapsed := time.Since(start)

		if err != nil {
			b.Fatal(err)
		}

		for _, mask := range teamVision.UnitMasks {
			visionEngine.ReleaseMask(mask)
		}

		if i == 0 {
			fmt.Printf("Calculated vision for %d units in %v\n", unitCount, elapsed)
			fmt.Printf("Team vision mask size: %d bits\n", len(teamVision.TotalMask.bits)*64)
		}
	}
}

func BenchmarkVisionCalculationIncremental(b *testing.B) {
	mapWidth := 100
	mapHeight := 100
	unitCount := 200
	movePercentage := 0.1

	gameMap := NewGameMap(mapWidth, mapHeight, 32)
	gameMap.GenerateDefaultMap()

	unitManager := NewUnitManager(mapWidth, mapHeight)
	units := make([]*Unit, 0, unitCount)
	for i := 0; i < unitCount; i++ {
		x := float64(10 + (i%20)*4)
		y := float64(10 + (i/20)*4)
		unit := unitManager.AddUnit("test_player", x, y, 8, 1)
		units = append(units, unit)
	}

	visionEngine := NewVisionEngine(gameMap, unitManager)

	_, err := visionEngine.CalculateTeamVision(1, false)
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	b.ReportAllocs()

	moveCount := int(float64(unitCount) * movePercentage)

	for i := 0; i < b.N; i++ {
		for j := 0; j < moveCount; j++ {
			unitIdx := rand.Intn(unitCount)
			unit := units[unitIdx]
			newX := unit.X + (rand.Float64()-0.5)*2
			newY := unit.Y + (rand.Float64()-0.5)*2

			if newX < 1 {
				newX = 1
			}
			if newX > float64(mapWidth-1) {
				newX = float64(mapWidth - 1)
			}
			if newY < 1 {
				newY = 1
			}
			if newY > float64(mapHeight-1) {
				newY = float64(mapHeight - 1)
			}

			unitManager.MoveUnit(unit.ID, newX, newY)
		}

		start := time.Now()
		teamVision, err := visionEngine.CalculateTeamVision(1, true)
		elapsed := time.Since(start)

		if err != nil {
			b.Fatal(err)
		}

		unitManager.ClearAllDirty()

		if i == 0 {
			stats := unitManager.GetCacheStats()
			fmt.Printf("Incremental vision for %d units (%.0f%% moving): %v\n",
				unitCount, movePercentage*100, elapsed)
			fmt.Printf("Cache stats: %+v\n", stats)
		}

		for _, mask := range teamVision.UnitMasks {
		}
	}
}

func BenchmarkSingleUnitVision(b *testing.B) {
	mapWidth := 100
	mapHeight := 100

	gameMap := NewGameMap(mapWidth, mapHeight, 32)
	gameMap.GenerateDefaultMap()

	unitManager := NewUnitManager(mapWidth, mapHeight)
	unit := unitManager.AddUnit("test", 50, 50, 10, 1)

	visionEngine := NewVisionEngine(gameMap, unitManager)

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		mask := visionEngine.CalculateUnitVision(unit)
		visionEngine.ReleaseMask(mask)
	}
}

func BenchmarkSpatialGridQuery(b *testing.B) {
	mapWidth := 100
	mapHeight := 100
	unitCount := 200

	unitManager := NewUnitManager(mapWidth, mapHeight)
	for i := 0; i < unitCount; i++ {
		x := float64(rand.Intn(mapWidth-10) + 5)
		y := float64(rand.Intn(mapHeight-10) + 5)
		unitManager.AddUnit("test", x, y, 8, 1)
	}

	grid := unitManager.GetSpatialGrid()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		cx := rand.Intn(mapWidth-20) + 10
		cy := rand.Intn(mapHeight-20) + 10
		radius := rand.Intn(15) + 5
		_ = grid.QueryRadius(cx, cy, radius)
	}
}

func BenchmarkGroupUnitsByProximity(b *testing.B) {
	mapWidth := 100
	mapHeight := 100
	unitCount := 200

	gameMap := NewGameMap(mapWidth, mapHeight, 32)
	unitManager := NewUnitManager(mapWidth, mapHeight)
	visionEngine := NewVisionEngine(gameMap, unitManager)

	units := make([]*Unit, 0, unitCount)
	for i := 0; i < unitCount; i++ {
		cluster := i / 20
		baseX := (cluster%5)*15 + 15
		baseY := (cluster/5)*15 + 15
		x := float64(baseX + rand.Intn(10))
		y := float64(baseY + rand.Intn(10))
		unit := unitManager.AddUnit("test", x, y, 8, 1)
		units = append(units, unit)
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		groups := visionEngine.groupUnitsByProximity(units, 4)
		if i == 0 {
			fmt.Printf("Grouped %d units into %d groups\n", unitCount, len(groups))
		}
	}
}

func TestVisionAccuracy(t *testing.T) {
	mapWidth := 50
	mapHeight := 50

	gameMap := NewGameMap(mapWidth, mapHeight, 32)
	unitManager := NewUnitManager(mapWidth, mapHeight)
	visionEngine := NewVisionEngine(gameMap, unitManager)

	unit := unitManager.AddUnit("test", 25, 25, 5, 1)
	mask := visionEngine.CalculateUnitVision(unit)
	defer visionEngine.ReleaseMask(mask)

	if !mask.Get(25, 25) {
		t.Error("Unit position should be visible")
	}

	if mask.Get(25, 35) {
		t.Error("Position outside radius should not be visible")
	}

	expectedVisible := 0
	for y := 20; y <= 30; y++ {
		for x := 20; x <= 30; x++ {
			dx := x - 25
			dy := y - 25
			dist := float64(dx*dx + dy*dy)
			if dist <= 25 {
				expectedVisible++
			}
		}
	}

	actualVisible := 0
	for y := 0; y < mapHeight; y++ {
		for x := 0; x < mapWidth; x++ {
			if mask.Get(x, y) {
				actualVisible++
			}
		}
	}

	t.Logf("Expected visible tiles: ~%d, Actual: %d", expectedVisible, actualVisible)
}

func TestVisionWithObstacles(t *testing.T) {
	mapWidth := 30
	mapHeight := 30

	gameMap := NewGameMap(mapWidth, mapHeight, 32)
	for y := 10; y < 20; y++ {
		gameMap.SetTileType(15, y, TileTypeRock)
	}

	unitManager := NewUnitManager(mapWidth, mapHeight)
	visionEngine := NewVisionEngine(gameMap, unitManager)

	unit := unitManager.AddUnit("test", 10, 15, 10, 1)
	mask := visionEngine.CalculateUnitVision(unit)
	defer visionEngine.ReleaseMask(mask)

	if mask.Get(25, 15) {
		t.Error("Position behind rock wall should not be visible")
	}

	if !mask.Get(10, 10) {
		t.Error("Position in front of wall should be visible")
	}
}

func TestIncrementalVision(t *testing.T) {
	mapWidth := 50
	mapHeight := 50
	unitCount := 50

	gameMap := NewGameMap(mapWidth, mapHeight, 32)
	unitManager := NewUnitManager(mapWidth, mapHeight)
	visionEngine := NewVisionEngine(gameMap, unitManager)

	units := make([]*Unit, 0, unitCount)
	for i := 0; i < unitCount; i++ {
		x := float64(10 + (i%10)*3)
		y := float64(10 + (i/10)*3)
		unit := unitManager.AddUnit("test", x, y, 6, 1)
		units = append(units, unit)
	}

	result1, err := visionEngine.CalculateTeamVision(1, false)
	if err != nil {
		t.Fatal(err)
	}

	unitManager.MoveUnit(units[0].ID, units[0].X+1, units[0].Y)

	if !unitManager.HasDirtyUnits() {
		t.Error("Should have dirty units after move")
	}

	result2, err := visionEngine.CalculateTeamVision(1, true)
	if err != nil {
		t.Fatal(err)
	}

	visible1 := result1.TotalMask.Count()
	visible2 := result2.TotalMask.Count()

	t.Logf("Full update visible: %d, Incremental update visible: %d", visible1, visible2)

	if visible2 < visible1 {
		t.Error("Incremental update should not reduce visibility")
	}
}

func TestVisionVersioning(t *testing.T) {
	mapWidth := 30
	mapHeight := 30

	gameMap := NewGameMap(mapWidth, mapHeight, 32)
	unitManager := NewUnitManager(mapWidth, mapHeight)

	unitManager.AddUnit("test", 15, 15, 5, 1)

	if unitManager.DirtyCount() != 1 {
		t.Errorf("Expected 1 dirty unit, got %d", unitManager.DirtyCount())
	}

	unitManager.ClearAllDirty()

	if unitManager.DirtyCount() != 0 {
		t.Errorf("Expected 0 dirty units after clear, got %d", unitManager.DirtyCount())
	}
}

func TestMergeVisionMasks(t *testing.T) {
	mapWidth := 20
	mapHeight := 20

	mask1 := NewVisionMask(mapWidth, mapHeight)
	mask2 := NewVisionMask(mapWidth, mapHeight)

	mask1.Set(5, 5)
	mask2.Set(10, 10)

	mask1.Merge(mask2)

	if !mask1.Get(5, 5) || !mask1.Get(10, 10) {
		t.Error("Merge failed")
	}
}

func TestVisionCache(t *testing.T) {
	mapWidth := 30
	mapHeight := 30

	gameMap := NewGameMap(mapWidth, mapHeight, 32)
	unitManager := NewUnitManager(mapWidth, mapHeight)
	visionEngine := NewVisionEngine(gameMap, unitManager)

	unit := unitManager.AddUnit("test", 15, 15, 5, 1)

	mask1 := visionEngine.CalculateUnitVision(unit)

	if _, exists := unitManager.GetVisionCache(unit.ID); !exists {
		t.Error("Vision should be cached after calculation")
	}

	mask2 := visionEngine.CalculateUnitVision(unit)

	if mask1.Count() != mask2.Count() {
		t.Error("Cached vision should match")
	}

	visionEngine.ReleaseMask(mask1)
	visionEngine.ReleaseMask(mask2)
}

func BenchmarkLOSCache(b *testing.B) {
	mapWidth := 100
	mapHeight := 100

	gameMap := NewGameMap(mapWidth, mapHeight, 32)
	unitManager := NewUnitManager(mapWidth, mapHeight)
	visionEngine := NewVisionEngine(gameMap, unitManager)

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		x0 := rand.Intn(mapWidth-10) + 5
		y0 := rand.Intn(mapHeight-10) + 5
		x1 := x0 + rand.Intn(20) - 10
		y1 := y0 + rand.Intn(20) - 10
		visionEngine.hasLineOfSight(x0, y0, x1, y1)
	}
}
