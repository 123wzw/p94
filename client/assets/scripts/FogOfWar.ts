import { _decorator, Component, Node, Sprite, UITransform, Texture2D, ImageAsset, SpriteFrame, Color, Vec3, log, error } from 'cc';
import { FogState, VisionUpdate } from './types';

const { ccclass, property } = _decorator;

@ccclass('FogOfWar')
export class FogOfWar extends Component {
    @property(Sprite)
    exploredLayer: Sprite = null!;

    @property(Sprite)
    fogLayer: Sprite = null!;

    @property
    mapWidth: number = 100;

    @property
    mapHeight: number = 100;

    @property
    tileSize: number = 32;

    @property
    fadeEdgeWidth: number = 3;

    private exploredTexture: Texture2D | null = null;
    private fogTexture: Texture2D | null = null;

    private exploredData: Uint8Array | null = null;
    private fogData: Uint8Array | null = null;

    private exploredPixels: Uint8ClampedArray | null = null;
    private fogPixels: Uint8ClampedArray | null = null;

    private lastExploredBytes: number[] | null = null;
    private lastCurrentBytes: number[] | null = null;
    private lastDistanceBytes: number[] | null = null;
    private lastVersion: number = 0;
    private lastUpdateTime: number = 0;

    private pendingUpdate: VisionUpdate | null = null;
    private updateInProgress: boolean = false;
    private minUpdateInterval: number = 50;

    private outOfOrderCount: number = 0;
    private maxOutOfOrder: number = 5;

    init(width: number, height: number, tileSize: number): void {
        this.mapWidth = width;
        this.mapHeight = height;
        this.tileSize = tileSize;

        this.initTextures();
        this.node.getComponent(UITransform)?.setContentSize(
            width * tileSize,
            height * tileSize
        );

        this.clearFog();
    }

    private initTextures(): void {
        const pixelWidth = this.mapWidth;
        const pixelHeight = this.mapHeight;

        this.exploredPixels = new Uint8ClampedArray(pixelWidth * pixelHeight * 4);
        this.fogPixels = new Uint8ClampedArray(pixelWidth * pixelHeight * 4);

        this.exploredData = new Uint8Array(this.exploredPixels.buffer);
        this.fogData = new Uint8Array(this.fogPixels.buffer);

        const exploredImage = new ImageAsset();
        exploredImage.reset({
            _data: this.exploredData,
            width: pixelWidth,
            height: pixelHeight,
            format: Texture2D.PixelFormat.RGBA8888,
        });

        this.exploredTexture = new Texture2D();
        this.exploredTexture.image = exploredImage;
        this.exploredTexture.setFilters(Texture2D.Filter.LINEAR, Texture2D.Filter.LINEAR);

        const exploredSpriteFrame = new SpriteFrame();
        exploredSpriteFrame.texture = this.exploredTexture;
        this.exploredLayer.spriteFrame = exploredSpriteFrame;
        this.exploredLayer.getComponent(UITransform)?.setContentSize(
            this.mapWidth * this.tileSize,
            this.mapHeight * this.tileSize
        );

        const fogImage = new ImageAsset();
        fogImage.reset({
            _data: this.fogData,
            width: pixelWidth,
            height: pixelHeight,
            format: Texture2D.PixelFormat.RGBA8888,
        });

        this.fogTexture = new Texture2D();
        this.fogTexture.image = fogImage;
        this.fogTexture.setFilters(Texture2D.Filter.LINEAR, Texture2D.Filter.LINEAR);

        const fogSpriteFrame = new SpriteFrame();
        fogSpriteFrame.texture = this.fogTexture;
        this.fogLayer.spriteFrame = fogSpriteFrame;
        this.fogLayer.getComponent(UITransform)?.setContentSize(
            this.mapWidth * this.tileSize,
            this.mapHeight * this.tileSize
        );
    }

    clearFog(): void {
        if (!this.exploredPixels || !this.fogPixels) return;

        for (let i = 0; i < this.exploredPixels.length; i += 4) {
            this.exploredPixels[i] = 0;
            this.exploredPixels[i + 1] = 0;
            this.exploredPixels[i + 2] = 0;
            this.exploredPixels[i + 3] = 255;

            this.fogPixels[i] = 0;
            this.fogPixels[i + 1] = 0;
            this.fogPixels[i + 2] = 0;
            this.fogPixels[i + 3] = 255;
        }

        this.updateTextures();
    }

    updateVision(visionUpdate: VisionUpdate): void {
        if (!this.exploredPixels || !this.fogPixels) return;

        const now = Date.now();

        if (visionUpdate.version < this.lastVersion) {
            this.outOfOrderCount++;
            log(`[FogOfWar] Out-of-order update received. Version: ${visionUpdate.version}, Last: ${this.lastVersion}`);

            if (this.outOfOrderCount >= this.maxOutOfOrder || visionUpdate.is_full) {
                log(`[FogOfWar] Forcing full update due to out-of-order packets`);
                this.outOfOrderCount = 0;
            } else {
                return;
            }
        } else {
            this.outOfOrderCount = 0;
        }

        if (now - this.lastUpdateTime < this.minUpdateInterval && !visionUpdate.is_full) {
            this.pendingUpdate = visionUpdate;
            return;
        }

        this.processVisionUpdate(visionUpdate);
    }

    private processVisionUpdate(visionUpdate: VisionUpdate): void {
        if (!this.exploredPixels || !this.fogPixels) return;

        const { explored, current, distance, version, is_full } = visionUpdate;

        this.lastVersion = version;
        this.lastUpdateTime = Date.now();

        const totalTiles = this.mapWidth * this.mapHeight;
        const useDelta = !is_full && this.lastExploredBytes && this.lastCurrentBytes && this.lastDistanceBytes;
        const hasDistance = distance && distance.length === totalTiles;

        const fadeEdge = this.fadeEdgeWidth;
        let changedCount = 0;

        for (let y = 0; y < this.mapHeight; y++) {
            for (let x = 0; x < this.mapWidth; x++) {
                const idx = y * this.mapWidth + x;
                const pixelIdx = idx * 4;

                const isExplored = explored[idx] === 1;
                const isVisible = current[idx] === 1;

                if (useDelta) {
                    const wasExplored = this.lastExploredBytes![idx] === 1;
                    const wasVisible = this.lastCurrentBytes![idx] === 1;
                    const wasDist = this.lastDistanceBytes![idx];

                    if (isExplored === wasExplored && isVisible === wasVisible && (!hasDistance || distance[idx] === wasDist)) {
                        continue;
                    }
                    changedCount++;
                }

                if (isVisible) {
                    let fogAlpha = 0;
                    let exploredAlpha = 0;

                    if (hasDistance) {
                        const dist = distance[idx];
                        const fadeStart = fadeEdge;
                        if (dist <= fadeStart) {
                            fogAlpha = 0;
                            exploredAlpha = 0;
                        } else {
                            const t = Math.min(1.0, (dist - fadeStart) / fadeEdge);
                            fogAlpha = Math.floor(t * 180);
                            exploredAlpha = Math.floor(t * 180);
                        }
                    }

                    if (fogAlpha === 0) {
                        this.fogPixels[pixelIdx + 3] = 0;
                        this.exploredPixels[pixelIdx + 3] = 0;
                    } else {
                        this.fogPixels[pixelIdx] = 0;
                        this.fogPixels[pixelIdx + 1] = 0;
                        this.fogPixels[pixelIdx + 2] = 0;
                        this.fogPixels[pixelIdx + 3] = fogAlpha;
                        this.exploredPixels[pixelIdx] = 50;
                        this.exploredPixels[pixelIdx + 1] = 50;
                        this.exploredPixels[pixelIdx + 2] = 60;
                        this.exploredPixels[pixelIdx + 3] = exploredAlpha;
                    }
                } else if (isExplored) {
                    this.fogPixels[pixelIdx + 3] = 0;
                    this.exploredPixels[pixelIdx] = 50;
                    this.exploredPixels[pixelIdx + 1] = 50;
                    this.exploredPixels[pixelIdx + 2] = 60;
                    this.exploredPixels[pixelIdx + 3] = 180;
                } else {
                    this.fogPixels[pixelIdx] = 0;
                    this.fogPixels[pixelIdx + 1] = 0;
                    this.fogPixels[pixelIdx + 2] = 0;
                    this.fogPixels[pixelIdx + 3] = 255;
                    this.exploredPixels[pixelIdx + 3] = 0;
                }
            }
        }

        this.lastExploredBytes = [...explored];
        this.lastCurrentBytes = [...current];
        if (hasDistance) {
            this.lastDistanceBytes = [...distance];
        }

        if (useDelta) {
            log(`[FogOfWar] Delta update: ${changedCount}/${totalTiles} tiles changed, version ${version}`);
        } else {
            log(`[FogOfWar] Full update: ${totalTiles} tiles, version ${version}`);
        }

        this.updateTextures();
    }

    processPendingUpdate(): void {
        if (this.pendingUpdate) {
            const now = Date.now();
            if (now - this.lastUpdateTime >= this.minUpdateInterval) {
                const update = this.pendingUpdate;
                this.pendingUpdate = null;
                this.processVisionUpdate(update);
            }
        }
    }

    getFogState(x: number, y: number): FogState {
        if (x < 0 || x >= this.mapWidth || y < 0 || y >= this.mapHeight) {
            return FogState.UNEXPLORED;
        }

        const pixelIdx = (y * this.mapWidth + x) * 4;

        if (this.fogPixels![pixelIdx + 3] === 255) {
            return FogState.UNEXPLORED;
        } else if (this.exploredPixels![pixelIdx + 3] > 0) {
            return FogState.EXPLORED;
        } else {
            return FogState.VISIBLE;
        }
    }

    private updateTextures(): void {
        if (this.exploredTexture) {
            this.exploredTexture.uploadData(this.exploredData!);
        }
        if (this.fogTexture) {
            this.fogTexture.uploadData(this.fogData!);
        }
    }

    worldToTile(worldPos: Vec3): { x: number; y: number } {
        const nodePos = this.node.getComponent(UITransform)?.convertToNodeSpaceAR(worldPos);
        if (!nodePos) return { x: 0, y: 0 };

        const x = Math.floor((nodePos.x + this.mapWidth * this.tileSize / 2) / this.tileSize);
        const y = Math.floor((nodePos.y + this.mapHeight * this.tileSize / 2) / this.tileSize);

        return { x, y };
    }

    tileToWorld(tileX: number, tileY: number): Vec3 {
        const x = (tileX + 0.5) * this.tileSize - this.mapWidth * this.tileSize / 2;
        const y = (tileY + 0.5) * this.tileSize - this.mapHeight * this.tileSize / 2;
        return new Vec3(x, y, 0);
    }

    getMinimapData(): { explored: Uint8ClampedArray; current: Uint8ClampedArray; width: number; height: number } {
        const width = this.mapWidth;
        const height = this.mapHeight;
        const explored = new Uint8ClampedArray(width * height * 4);
        const current = new Uint8ClampedArray(width * height * 4);

        for (let i = 0; i < width * height; i++) {
            const fogAlpha = this.fogPixels![i * 4 + 3];
            const exploredAlpha = this.exploredPixels![i * 4 + 3];

            explored[i * 4] = 100;
            explored[i * 4 + 1] = 100;
            explored[i * 4 + 2] = 120;
            explored[i * 4 + 3] = fogAlpha === 255 ? 0 : 200;

            current[i * 4] = 80;
            current[i * 4 + 1] = 200;
            current[i * 4 + 2] = 120;
            current[i * 4 + 3] = (fogAlpha === 0 && exploredAlpha === 0) ? 150 : 0;
        }

        return { explored, current, width, height };
    }
}
