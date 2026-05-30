package game

import (
	"math"
	"sort"
	"sync"
)

type VisionMask struct {
	width, height int
	bits         []uint64
}

func NewVisionMask(width, height int) *VisionMask {
	size := (width*height + 63) / 64
	return &VisionMask{
		width:  width,
		height: height,
		bits:   make([]uint64, size),
	}
}

func (vm *VisionMask) Set(x, y int) {
	if x < 0 || x >= vm.width || y < 0 || y >= vm.height {
		return
	}
	idx := y*vm.width + x
	vm.bits[idx>>6] |= 1 << (idx & 63)
}

func (vm *VisionMask) Get(x, y int) bool {
	if x < 0 || x >= vm.width || y < 0 || y >= vm.height {
		return false
	}
	idx := y*vm.width + x
	return (vm.bits[idx>>6] & (1 << (idx & 63))) != 0
}

func (vm *VisionMask) Clear() {
	for i := range vm.bits {
		vm.bits[i] = 0
	}
}

func (vm *VisionMask) Merge(other *VisionMask) {
	minLen := len(vm.bits)
	if len(other.bits) < minLen {
		minLen = len(other.bits)
	}
	for i := 0; i < minLen; i++ {
		vm.bits[i] |= other.bits[i]
	}
}

func (vm *VisionMask) Subtract(other *VisionMask) {
	minLen := len(vm.bits)
	if len(other.bits) < minLen {
		minLen = len(other.bits)
	}
	for i := 0; i < minLen; i++ {
		vm.bits[i] &= ^other.bits[i]
	}
}

func (vm *VisionMask) IsEmpty() bool {
	for _, b := range vm.bits {
		if b != 0 {
			return false
		}
	}
	return true
}

func (vm *VisionMask) Count() int {
	count := 0
	for _, b := range vm.bits {
		for b != 0 {
			count += int(b & 1)
			b >>= 1
		}
	}
	return count
}

func (vm *VisionMask) ToBytes() []byte {
	result := make([]byte, vm.width*vm.height)
	for y := 0; y < vm.height; y++ {
		for x := 0; x < vm.width; x++ {
			if vm.Get(x, y) {
				result[y*vm.width+x] = 1
			}
		}
	}
	return result
}

type DistanceMap struct {
	width, height int
	distances     []uint8
}

func NewDistanceMap(width, height int) *DistanceMap {
	return &DistanceMap{
		width:     width,
		height:    height,
		distances: make([]uint8, width*height),
	}
}

func (dm *DistanceMap) Set(x, y int, dist uint8) {
	if x < 0 || x >= dm.width || y < 0 || y >= dm.height {
		return
	}
	dm.distances[y*dm.width+x] = dist
}

func (dm *DistanceMap) Get(x, y int) uint8 {
	if x < 0 || x >= dm.width || y < 0 || y >= dm.height {
		return 255
	}
	return dm.distances[y*dm.width+x]
}

func (dm *DistanceMap) ToBytes() []byte {
	result := make([]byte, len(dm.distances))
	copy(result, dm.distances)
	return result
}

func (dm *DistanceMap) Width() int  { return dm.width }
func (dm *DistanceMap) Height() int { return dm.height }

func (dm *DistanceMap) MergeMin(other *DistanceMap) {
	minLen := len(dm.distances)
	if len(other.distances) < minLen {
		minLen = len(other.distances)
	}
	for i := 0; i < minLen; i++ {
		if other.distances[i] < dm.distances[i] {
			dm.distances[i] = other.distances[i]
		}
	}
}

func (vm *VisionMask) Clone() *VisionMask {
	clone := NewVisionMask(vm.width, vm.height)
	copy(clone.bits, vm.bits)
	return clone
}

func (vm *VisionMask) Bits() []uint64 {
	return vm.bits
}

func (vm *VisionMask) Width() int {
	return vm.width
}

func (vm *VisionMask) Height() int {
	return vm.height
}

func (vm *VisionMask) SetBits(bits []uint64) {
	if len(bits) <= len(vm.bits) {
		copy(vm.bits, bits)
	}
}

type UnitGroup struct {
	centerX, centerY int
	radius           int
	units            []*Unit
}

type VisionEngine struct {
	gameMap      *GameMap
	unitManager  *UnitManager
	masks        sync.Pool
	workerCount  int

	losCache   map[int]bool
	losCacheMu sync.RWMutex
}

func NewVisionEngine(gameMap *GameMap, unitManager *UnitManager) *VisionEngine {
	ve := &VisionEngine{
		gameMap:     gameMap,
		unitManager: unitManager,
		workerCount: 4,
		losCache:    make(map[int]bool, 65536),
	}
	ve.masks.New = func() interface{} {
		return NewVisionMask(gameMap.Width, gameMap.Height)
	}
	return ve
}

type visionJob struct {
	unit    *Unit
	mask    *VisionMask
	distMap *DistanceMap
}

type visionResult struct {
	unitID  uint64
	mask    *VisionMask
	distMap *DistanceMap
	cached  bool
}

func (ve *VisionEngine) losKey(x0, y0, x1, y1 int) int {
	return (x0 & 0xFFFF) | ((y0 & 0xFFFF) << 16) | ((x1 & 0xFFFF) << 32) | ((y1 & 0xFFFF) << 48)
}

func (ve *VisionEngine) hasLineOfSight(x0, y0, x1, y1 int) bool {
	key := ve.losKey(x0, y0, x1, y1)

	ve.losCacheMu.RLock()
	if cached, exists := ve.losCache[key]; exists {
		ve.losCacheMu.RUnlock()
		return cached
	}
	ve.losCacheMu.RUnlock()

	result := ve.computeLineOfSight(x0, y0, x1, y1)

	ve.losCacheMu.Lock()
	ve.losCache[key] = result
	ve.losCacheMu.Unlock()

	return result
}

func (ve *VisionEngine) computeLineOfSight(x0, y0, x1, y1 int) bool {
	dx := abs(x1 - x0)
	dy := abs(y1 - y0)
	sx := 1
	sy := 1

	if x0 >= x1 {
		sx = -1
	}
	if y0 >= y1 {
		sy = -1
	}

	err := dx - dy
	x := x0
	y := y0

	steps := 0
	maxSteps := dx + dy + 1

	for steps < maxSteps {
		if x == x1 && y == y1 {
			return true
		}
		if ve.gameMap.BlocksSight(x, y) && !(x == x0 && y == y0) {
			return false
		}

		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x += sx
		}
		if e2 < dx {
			err += dx
			y += sy
		}
		steps++
	}

	return x == x1 && y == y1
}

func (ve *VisionEngine) ClearLOSCache() {
	ve.losCacheMu.Lock()
	ve.losCache = make(map[int]bool, 65536)
	ve.losCacheMu.Unlock()
}

func (ve *VisionEngine) groupUnitsByProximity(units []*Unit, mergeRadius int) []*UnitGroup {
	if len(units) == 0 {
		return nil
	}

	sort.Slice(units, func(i, j int) bool {
		xi := int(math.Floor(units[i].X))
		yi := int(math.Floor(units[i].Y))
		xj := int(math.Floor(units[j].X))
		yj := int(math.Floor(units[j].Y))

		if xi != xj {
			return xi < xj
		}
		return yi < yj
	})

	var groups []*UnitGroup
	visited := make(map[uint64]bool)

	for i, unit := range units {
		if visited[unit.ID] {
			continue
		}

		cx := int(math.Floor(unit.X))
		cy := int(math.Floor(unit.Y))
		maxRadius := unit.SightRadius

		group := &UnitGroup{
			centerX: cx,
			centerY: cy,
			radius:  maxRadius,
			units:   []*Unit{unit},
		}
		visited[unit.ID] = true

		for j := i + 1; j < len(units); j++ {
			other := units[j]
			if visited[other.ID] {
				continue
			}

			ox := int(math.Floor(other.X))
			oy := int(math.Floor(other.Y))

			dx := ox - cx
			dy := oy - cy
			distSq := dx*dx + dy*dy

			mergeDist := mergeRadius * mergeRadius
			if distSq <= mergeDist {
				group.units = append(group.units, other)
				visited[other.ID] = true

				if other.SightRadius > maxRadius {
					maxRadius = other.SightRadius
					group.radius = maxRadius
				}
			}
		}

		groups = append(groups, group)
	}

	return groups
}

func (ve *VisionEngine) CalculateUnitVision(unit *Unit) *VisionMask {
	if cachedMask, exists := ve.unitManager.GetVisionCache(unit.ID); exists {
		return cachedMask.Clone()
	}

	mask := ve.masks.Get().(*VisionMask)
	mask.Clear()

	cx := int(math.Floor(unit.X))
	cy := int(math.Floor(unit.Y))
	r := unit.SightRadius

	ve.computeOptimizedBFS(cx, cy, r, mask, nil)

	ve.unitManager.SetVisionCache(unit.ID, mask.Clone())

	return mask
}

func (ve *VisionEngine) computeOptimizedBFS(cx, cy, radius int, mask *VisionMask, distMap *DistanceMap) {
	type bfsPoint struct {
		x, y int
		dist uint8
	}

	visited := make(map[int]struct{}, radius*radius*4)
	queue := make([]bfsPoint, 0, radius*radius*2)

	queue = append(queue, bfsPoint{cx, cy, 0})
	visited[cy*ve.gameMap.Width+cx] = struct{}{}

	radiusSq := radius * radius

	ddx := []int{-1, 1, 0, 0, -1, -1, 1, 1}
	ddy := []int{0, 0, -1, 1, -1, 1, -1, 1}

	processed := 0
	maxProcessed := (radius*2 + 1) * (radius*2 + 1)

	for len(queue) > 0 && processed < maxProcessed {
		p := queue[0]
		queue = queue[1:]
		processed++

		mask.Set(p.x, p.y)
		if distMap != nil {
			existing := distMap.Get(p.x, p.y)
			if p.dist < existing {
				distMap.Set(p.x, p.y, p.dist)
			}
		}

		distX := p.x - cx
		distY := p.y - cy
		distSq := distX*distX + distY*distY

		if distSq >= radiusSq {
			continue
		}

		if ve.gameMap.BlocksSight(p.x, p.y) && !(p.x == cx && p.y == cy) {
			continue
		}

		for i := 0; i < 8; i++ {
			nx := p.x + ddx[i]
			ny := p.y + ddy[i]

			if nx < 0 || nx >= ve.gameMap.Width || ny < 0 || ny >= ve.gameMap.Height {
				continue
			}

			key := ny*ve.gameMap.Width + nx
			if _, exists := visited[key]; exists {
				continue
			}

			ndx := nx - cx
			ndy := ny - cy
			ndistSq := ndx*ndx + ndy*ndy

			if ndistSq > radiusSq {
				continue
			}

			if ve.hasLineOfSight(cx, cy, nx, ny) {
				visited[key] = struct{}{}
				nextDist := p.dist + 1
				if nextDist > 255 {
					nextDist = 255
				}
				queue = append(queue, bfsPoint{nx, ny, nextDist})
			}
		}
	}
}

type TeamVisionResult struct {
	TotalMask   *VisionMask
	DistanceMap *DistanceMap
	UnitMasks   map[uint64]*VisionMask
}

func (ve *VisionEngine) CalculateTeamVision(team int, incremental bool) (*TeamVisionResult, error) {
	var unitsToProcess []*Unit

	if incremental {
		unitsToProcess = ve.unitManager.GetDirtyUnitsByTeam(team)
	} else {
		unitsToProcess = ve.unitManager.GetUnitsByTeam(team)
	}

	if len(unitsToProcess) == 0 && incremental {
		unitsToProcess = ve.unitManager.GetUnitsByTeam(team)
		incremental = false
	}

	groups := ve.groupUnitsByProximity(unitsToProcess, 4)

	unitMasks := make(map[uint64]*VisionMask, len(unitsToProcess))
	totalMask := NewVisionMask(ve.gameMap.Width, ve.gameMap.Height)
	totalDistMap := NewDistanceMap(ve.gameMap.Width, ve.gameMap.Height)
	for i := range totalDistMap.distances {
		totalDistMap.distances[i] = 255
	}

	if incremental {
		allUnits := ve.unitManager.GetUnitsByTeam(team)
		for _, u := range allUnits {
			if cachedMask, exists := ve.unitManager.GetVisionCache(u.ID); exists {
				totalMask.Merge(cachedMask)
				unitMasks[u.ID] = cachedMask
			}
		}
		if cachedDistMap, exists := ve.unitManager.GetDistanceCache(team); exists {
			totalDistMap.MergeMin(cachedDistMap)
		}
	}

	jobs := make(chan visionJob, len(groups)*4)
	results := make(chan visionResult, len(groups)*4)

	for w := 0; w < ve.workerCount; w++ {
		go ve.visionWorker(jobs, results)
	}

	jobCount := 0
	for _, group := range groups {
		for _, unit := range group.units {
			if incremental {
				if cachedMask, exists := ve.unitManager.GetVisionCache(unit.ID); exists {
					unitMasks[unit.ID] = cachedMask
					ve.unitManager.ClearDirty(unit.ID)
					continue
				}
			}

			mask := ve.masks.Get().(*VisionMask)
			mask.Clear()
			distMap := NewDistanceMap(ve.gameMap.Width, ve.gameMap.Height)
			for i := range distMap.distances {
				distMap.distances[i] = 255
			}
			jobs <- visionJob{unit: unit, mask: mask, distMap: distMap}
			jobCount++
		}
	}
	close(jobs)

	for i := 0; i < jobCount; i++ {
		res := <-results
		unitMasks[res.unitID] = res.mask
		totalMask.Merge(res.mask)
		totalDistMap.MergeMin(res.distMap)
		ve.unitManager.ClearDirty(res.unitID)
	}

	ve.unitManager.SetDistanceCache(team, totalDistMap)

	return &TeamVisionResult{
		TotalMask:   totalMask,
		DistanceMap: totalDistMap,
		UnitMasks:   unitMasks,
	}, nil
}

func (ve *VisionEngine) visionWorker(jobs <-chan visionJob, results chan<- visionResult) {
	for job := range jobs {
		cx := int(math.Floor(job.unit.X))
		cy := int(math.Floor(job.unit.Y))
		r := job.unit.SightRadius

		ve.computeOptimizedBFS(cx, cy, r, job.mask, job.distMap)

		results <- visionResult{
			unitID:  job.unit.ID,
			mask:    job.mask,
			distMap: job.distMap,
			cached:  false,
		}
	}
}

func (ve *VisionEngine) ReleaseMask(mask *VisionMask) {
	ve.masks.Put(mask)
}

func (ve *VisionEngine) GetStats() map[string]interface{} {
	ve.losCacheMu.RLock()
	defer ve.losCacheMu.RUnlock()

	return map[string]interface{}{
		"los_cache_size": len(ve.losCache),
		"worker_count":   ve.workerCount,
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
