package game

const (
	TileTypeGrass  = 0
	TileTypeWater  = 1
	TileTypeForest = 2
	TileTypeRock   = 3
)

type Tile struct {
	X, Y     int
	Type     int
	Walkable bool
	SightBlock bool
}

type GameMap struct {
	Width     int
	Height    int
	TileSize  int
	Tiles     []Tile
}

func NewGameMap(width, height, tileSize int) *GameMap {
	tiles := make([]Tile, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			idx := y*width + x
			tiles[idx] = Tile{
				X:          x,
				Y:          y,
				Type:       TileTypeGrass,
				Walkable:   true,
				SightBlock: false,
			}
		}
	}
	return &GameMap{
		Width:    width,
		Height:   height,
		TileSize: tileSize,
		Tiles:    tiles,
	}
}

func (m *GameMap) GetTile(x, y int) *Tile {
	if x < 0 || x >= m.Width || y < 0 || y >= m.Height {
		return nil
	}
	return &m.Tiles[y*m.Width+x]
}

func (m *GameMap) SetTileType(x, y, tileType int) {
	tile := m.GetTile(x, y)
	if tile == nil {
		return
	}
	tile.Type = tileType
	switch tileType {
	case TileTypeWater, TileTypeRock:
		tile.Walkable = false
		tile.SightBlock = tileType == TileTypeRock
	case TileTypeForest:
		tile.Walkable = true
		tile.SightBlock = true
	default:
		tile.Walkable = true
		tile.SightBlock = false
	}
}

func (m *GameMap) IsWalkable(x, y int) bool {
	tile := m.GetTile(x, y)
	return tile != nil && tile.Walkable
}

func (m *GameMap) BlocksSight(x, y int) bool {
	tile := m.GetTile(x, y)
	return tile == nil || tile.SightBlock
}

func (m *GameMap) GenerateDefaultMap() {
	for y := 5; y < 15; y++ {
		for x := 20; x < 40; x++ {
			m.SetTileType(x, y, TileTypeWater)
		}
	}
	for y := 30; y < 50; y++ {
		for x := 60; x < 75; x++ {
			m.SetTileType(x, y, TileTypeForest)
		}
	}
	for y := 60; y < 70; y++ {
		for x := 10; x < 25; x++ {
			m.SetTileType(x, y, TileTypeRock)
		}
	}
	for y := 75; y < 90; y++ {
		for x := 50; x < 70; x++ {
			m.SetTileType(x, y, TileTypeForest)
		}
	}
}
