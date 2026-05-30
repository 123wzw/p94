import { _decorator, Component, Node, Vec3, Vec2, EventTouch, Camera, UITransform, input, Input, KeyCode, EventKeyboard, log, Label } from 'cc';
import { NetworkManager } from './NetworkManager';
import { FogOfWar } from './FogOfWar';
import { MapRenderer } from './MapRenderer';
import { UnitManager } from './UnitManager';
import { Minimap } from './Minimap';
import { CameraAnimator } from './CameraAnimator';
import { VisionCache } from './VisionCache';
import { MessageType, MapInfo, VisionUpdate, UnitsUpdate, UnitInfo } from './types';

const { ccclass, property } = _decorator;

@ccclass('GameController')
export class GameController extends Component {
    @property(NetworkManager)
    networkManager: NetworkManager = null!;

    @property(FogOfWar)
    fogOfWar: FogOfWar = null!;

    @property(MapRenderer)
    mapRenderer: MapRenderer = null!;

    @property(UnitManager)
    unitManager: UnitManager = null!;

    @property(Minimap)
    minimap: Minimap = null!;

    @property(Camera)
    mainCamera: Camera = null!;

    @property(CameraAnimator)
    cameraAnimator: CameraAnimator = null!;

    @property(Node)
    mapRoot: Node = null!;

    @property(Node)
    uiRoot: Node = null!;

    @property(Label)
    statusLabel: Label = null!;

    @property(Label)
    fpsLabel: Label = null!;

    private playerId = `player_${Date.now()}`;
    private playerTeam = 1;
    private selectedUnitId: number | null = null;

    private isDragging = false;
    private lastMousePos = new Vec2();
    private cameraVelocity = new Vec3();

    private frameCount = 0;
    private fpsTime = 0;

    private userInteracting = false;
    private userInteractionTimeout: number = 0;

    private visionCache: VisionCache = new VisionCache();
    private cacheSaveInterval: number = 30;
    private cacheSaveTimer: number = 0;
    private lastCacheVersion: number = 0;

    onLoad(): void {
        this.networkManager.onMessage = this.onMessage.bind(this);
        this.networkManager.onConnected = this.onConnected.bind(this);
        this.networkManager.onDisconnected = this.onDisconnected.bind(this);

        input.on(Input.EventType.MOUSE_DOWN, this.onMouseDown, this);
        input.on(Input.EventType.MOUSE_UP, this.onMouseUp, this);
        input.on(Input.EventType.MOUSE_MOVE, this.onMouseMove, this);
        input.on(Input.EventType.KEY_DOWN, this.onKeyDown, this);
        input.on(Input.EventType.TOUCH_START, this.onTouchStart, this);
        input.on(Input.EventType.TOUCH_MOVE, this.onTouchMove, this);
        input.on(Input.EventType.TOUCH_END, this.onTouchEnd, this);

        this.visionCache.init(VisionCache.STORAGE_TYPE_INDEXED_DB);

        this.updateStatus('Connecting to server...');
        this.networkManager.connect(this.playerId, this.playerTeam);
    }

    onDestroy(): void {
        input.off(Input.EventType.MOUSE_DOWN, this.onMouseDown, this);
        input.off(Input.EventType.MOUSE_UP, this.onMouseUp, this);
        input.off(Input.EventType.MOUSE_MOVE, this.onMouseMove, this);
        input.off(Input.EventType.KEY_DOWN, this.onKeyDown, this);
        input.off(Input.EventType.TOUCH_START, this.onTouchStart, this);
        input.off(Input.EventType.TOUCH_MOVE, this.onTouchMove, this);
        input.off(Input.EventType.TOUCH_END, this.onTouchEnd, this);
    }

    update(deltaTime: number): void {
        this.updateCamera(deltaTime);
        this.updateFPS(deltaTime);
        this.updateMinimap();
        this.fogOfWar.processPendingUpdate();

        if (this.userInteracting) {
            this.userInteractionTimeout -= deltaTime;
            if (this.userInteractionTimeout <= 0) {
                this.userInteracting = false;
            }
        }
    }

    private onMessage(type: MessageType, payload: any): void {
        switch (type) {
            case MessageType.MAP_INFO:
                this.handleMapInfo(payload as MapInfo);
                break;
            case MessageType.VISION_UPDATE:
                this.handleVisionUpdate(payload as VisionUpdate);
                break;
            case MessageType.UNITS_UPDATE:
                this.handleUnitsUpdate(payload as UnitsUpdate);
                break;
        }
    }

    private onConnected(): void {
        this.updateStatus('Connected! Waiting for map data...');
        this.unitManager.setPlayerTeam(this.playerTeam);
    }

    private onDisconnected(): void {
        this.updateStatus('Disconnected from server');
    }

    private handleMapInfo(mapInfo: MapInfo): void {
        log('Received map info:', mapInfo.width, 'x', mapInfo.height);

        this.mapRenderer.init(mapInfo);
        this.fogOfWar.init(mapInfo.width, mapInfo.height, mapInfo.tile_size);
        this.unitManager.tileSize = mapInfo.tile_size;
        this.minimap.init(mapInfo.width, mapInfo.height);

        this.visionCache.loadExplored(this.playerId).then((cached) => {
            if (cached && cached.width === mapInfo.width && cached.height === mapInfo.height) {
                log(`[GameController] Loaded local cache: version ${cached.version}, ${cached.width}x${cached.height}`);
                this.lastCacheVersion = cached.version;

                const totalTiles = cached.width * cached.height;
                const currentArr = new Array<number>(totalTiles).fill(0);
                this.fogOfWar.updateVision({
                    player_id: this.playerId,
                    width: cached.width,
                    height: cached.height,
                    explored: cached.explored,
                    current: currentArr,
                    distance: [],
                    version: 0,
                    timestamp: 0,
                    is_full: true,
                });
                this.minimap.updateFog();
            }
        });

        this.updateStatus(`Map loaded: ${mapInfo.width}x${mapInfo.height}. Press 1 to add 190 units for stress test.`);

        setTimeout(() => {
            this.networkManager.sendAddUnits(190);
        }, 1000);
    }

    private handleVisionUpdate(vision: VisionUpdate): void {
        this.fogOfWar.updateVision(vision);
        this.minimap.updateFog();

        this.cacheSaveTimer++;
        if (this.cacheSaveTimer >= this.cacheSaveInterval && vision.version > this.lastCacheVersion) {
            this.cacheSaveTimer = 0;
            this.lastCacheVersion = vision.version;

            this.visionCache.saveExplored(
                this.playerId,
                vision.explored,
                vision.width,
                vision.height,
                vision.version
            );
        }
    }

    private handleUnitsUpdate(units: UnitsUpdate): void {
        this.unitManager.updateUnits(units.units);
        this.minimap.updateUnits(units.units, this.playerTeam);
    }

    private markUserInteraction(): void {
        this.userInteracting = true;
        this.userInteractionTimeout = 0.5;

        if (this.cameraAnimator && this.cameraAnimator.IsFlying) {
            this.cameraAnimator.interrupt();
        }
    }

    private onMouseDown(event: EventTouch): void {
        const mousePos = event.getUILocation();

        if (this.isClickOnMinimap(mousePos)) {
            this.handleMinimapClick(mousePos);
            return;
        }

        this.markUserInteraction();

        const worldPos = this.screenToWorld(mousePos);

        const clickedUnit = this.unitManager.getSelectedUnit(worldPos);
        if (clickedUnit !== null) {
            this.selectUnit(clickedUnit);
        } else if (this.selectedUnitId !== null) {
            const tilePos = this.fogOfWar.worldToTile(worldPos);
            if (this.mapRenderer.isWalkable(tilePos.x, tilePos.y)) {
                this.networkManager.sendMoveUnit(this.selectedUnitId, tilePos.x, tilePos.y);
            }
        } else {
            this.isDragging = true;
            this.lastMousePos.set(mousePos.x, mousePos.y);
        }
    }

    private onMouseUp(): void {
        this.isDragging = false;
    }

    private onMouseMove(event: EventTouch): void {
        const mousePos = event.getUILocation();

        if (this.isDragging) {
            this.markUserInteraction();

            const dx = mousePos.x - this.lastMousePos.x;
            const dy = mousePos.y - this.lastMousePos.y;

            const moveSpeed = 0.5;
            this.cameraVelocity.x = -dx * moveSpeed;
            this.cameraVelocity.y = -dy * moveSpeed;

            this.lastMousePos.set(mousePos.x, mousePos.y);
        }
    }

    private onTouchStart(event: EventTouch): void {
        this.markUserInteraction();

        const touchPos = event.getUILocation();
        const worldPos = this.screenToWorld(touchPos);

        const clickedUnit = this.unitManager.getSelectedUnit(worldPos);
        if (clickedUnit !== null) {
            this.selectUnit(clickedUnit);
        } else if (this.selectedUnitId !== null) {
            const tilePos = this.fogOfWar.worldToTile(worldPos);
            if (this.mapRenderer.isWalkable(tilePos.x, tilePos.y)) {
                this.networkManager.sendMoveUnit(this.selectedUnitId, tilePos.x, tilePos.y);
            }
        }
    }

    private onTouchMove(event: EventTouch): void {
        this.markUserInteraction();

        const touches = event.getAllTouches();
        if (touches.length === 1) {
            const touch = touches[0];
            const delta = touch.getDelta();

            const moveSpeed = 0.5;
            this.cameraVelocity.x = delta.x * moveSpeed;
            this.cameraVelocity.y = delta.y * moveSpeed;
        }
    }

    private onTouchEnd(): void {
        this.cameraVelocity.set(0, 0, 0);
    }

    private onKeyDown(event: EventKeyboard): void {
        this.markUserInteraction();

        const moveSpeed = 500;

        switch (event.keyCode) {
            case KeyCode.KEY_W:
            case KeyCode.ARROW_UP:
                this.cameraVelocity.y = moveSpeed;
                break;
            case KeyCode.KEY_S:
            case KeyCode.ARROW_DOWN:
                this.cameraVelocity.y = -moveSpeed;
                break;
            case KeyCode.KEY_A:
            case KeyCode.ARROW_LEFT:
                this.cameraVelocity.x = -moveSpeed;
                break;
            case KeyCode.KEY_D:
            case KeyCode.ARROW_RIGHT:
                this.cameraVelocity.x = moveSpeed;
                break;
            case KeyCode.KEY_1:
                this.networkManager.sendAddUnits(190);
                this.updateStatus('Adding 190 units for stress test...');
                break;
            case KeyCode.ESCAPE:
                this.selectUnit(null);
                break;
        }
    }

    private updateCamera(deltaTime: number): void {
        if (this.cameraAnimator && this.cameraAnimator.IsFlying) {
            return;
        }

        if (this.cameraVelocity.length() > 0) {
            const newPos = new Vec3(
                this.mainCamera.node.position.x + this.cameraVelocity.x * deltaTime,
                this.mainCamera.node.position.y + this.cameraVelocity.y * deltaTime,
                this.mainCamera.node.position.z
            );

            const mapWidth = this.fogOfWar['mapWidth'] * this.fogOfWar['tileSize'];
            const mapHeight = this.fogOfWar['mapHeight'] * this.fogOfWar['tileSize'];
            const halfMapW = mapWidth / 2;
            const halfMapH = mapHeight / 2;

            newPos.x = Math.max(-halfMapW, Math.min(halfMapW, newPos.x));
            newPos.y = Math.max(-halfMapH, Math.min(halfMapH, newPos.y));

            this.mainCamera.node.setPosition(newPos);

            if (!this.isDragging) {
                this.cameraVelocity.multiplyScalar(0.9);
                if (this.cameraVelocity.length() < 1) {
                    this.cameraVelocity.set(0, 0, 0);
                }
            }
        }
    }

    private updateMinimap(): void {
        const cameraPos = this.mainCamera.node.position;
        const viewSize = this.mainCamera.getComponent(UITransform)?.contentSize;
        if (viewSize) {
            this.minimap.updateViewIndicator(cameraPos, viewSize.width, viewSize.height);
        }
    }

    private screenToWorld(screenPos: Vec2): Vec3 {
        const worldPos = new Vec3();
        this.mainCamera.screenToWorld(worldPos, new Vec3(screenPos.x, screenPos.y, 0));
        return worldPos;
    }

    private selectUnit(unitId: number | null): void {
        this.selectedUnitId = unitId;
        this.unitManager.highlightUnit(unitId);

        if (unitId !== null) {
            const unitData = this.unitManager.getUnitData(unitId);
            if (unitData) {
                this.updateStatus(`Selected unit #${unitId} at (${unitData.x.toFixed(1)}, ${unitData.y.toFixed(1)})`);
            }
        } else {
            this.updateStatus('No unit selected');
        }
    }

    private isClickOnMinimap(pos: Vec2): boolean {
        const minimapUIT = this.minimap.node.getComponent(UITransform);
        if (!minimapUIT) return false;

        const worldPos = new Vec3();
        this.uiRoot.getComponent(UITransform)?.convertToNodeSpaceAR(worldPos, new Vec3(pos.x, pos.y, 0));

        const minimapRect = minimapUIT.getBoundingBox();
        return minimapRect.contains(new Vec2(worldPos.x, worldPos.y));
    }

    private handleMinimapClick(pos: Vec2): void {
        const minimapUIT = this.minimap.node.getComponent(UITransform);
        if (!minimapUIT) return;

        const uiPos = new Vec3();
        this.uiRoot.getComponent(UITransform)?.convertToNodeSpaceAR(uiPos, new Vec3(pos.x, pos.y, 0));

        const localPos = minimapUIT.convertToNodeSpaceAR(uiPos);
        const worldPos = this.minimap.minimapToWorld(new Vec2(localPos.x, localPos.y));

        if (this.cameraAnimator) {
            this.cameraAnimator.flyTo(new Vec3(worldPos.x, worldPos.y, this.mainCamera.node.position.z));
        } else {
            this.mainCamera.node.setPosition(worldPos.x, worldPos.y, this.mainCamera.node.position.z);
        }
    }

    private updateStatus(text: string): void {
        if (this.statusLabel) {
            this.statusLabel.string = text;
        }
        log(text);
    }

    private updateFPS(deltaTime: number): void {
        this.frameCount++;
        this.fpsTime += deltaTime;

        if (this.fpsTime >= 1) {
            const fps = Math.round(this.frameCount / this.fpsTime);
            if (this.fpsLabel) {
                this.fpsLabel.string = `FPS: ${fps} | Units: ${this.unitManager.getAllUnits().length}`;
            }
            this.frameCount = 0;
            this.fpsTime = 0;
        }
    }
}
