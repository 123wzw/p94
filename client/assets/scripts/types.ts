export enum MessageType {
    JOIN = 'join',
    MOVE_UNIT = 'move_unit',
    VISION_UPDATE = 'vision_update',
    UNITS_UPDATE = 'units_update',
    MAP_INFO = 'map_info',
    PING = 'ping',
    PONG = 'pong',
    ADD_UNITS = 'add_units',
}

export interface Message {
    type: MessageType;
    payload: any;
}

export interface JoinRequest {
    player_id: string;
    team: number;
}

export interface MoveUnitRequest {
    unit_id: number;
    x: number;
    y: number;
}

export interface VisionUpdate {
    player_id: string;
    width: number;
    height: number;
    explored: number[];
    current: number[];
    distance: number[];
    version: number;
    timestamp: number;
    is_full: boolean;
}

export interface UnitInfo {
    id: number;
    team: number;
    x: number;
    y: number;
    sight_radius: number;
    visible: boolean;
}

export interface UnitsUpdate {
    units: UnitInfo[];
}

export interface MapInfo {
    width: number;
    height: number;
    tile_size: number;
    tiles: number[];
}

export enum TileType {
    GRASS = 0,
    WATER = 1,
    FOREST = 2,
    ROCK = 3,
}

export interface TileData {
    type: TileType;
    walkable: boolean;
    sightBlock: boolean;
}

export enum FogState {
    UNEXPLORED = 0,
    EXPLORED = 1,
    VISIBLE = 2,
}
