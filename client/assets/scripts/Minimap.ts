import { _decorator, Component, Sprite, UITransform, Texture2D, ImageAsset, SpriteFrame, Vec2, Vec3, Node, Graphics, Color } from 'cc';
import { FogOfWar } from './FogOfWar';
import { UnitInfo } from './types';

const { ccclass, property } = _decorator;

@ccclass('Minimap')
export class Minimap extends Component {
    @property(Sprite)
    exploredLayer: Sprite = null!;

    @property(Sprite)
    currentVisionLayer: Sprite = null!;

    @property(Sprite)
    unitsLayer: Sprite = null!;

    @property(Node)
    viewIndicator: Node = null!;

    @property(FogOfWar)
    fogOfWar: FogOfWar = null!;

    @property
    minimapWidth: number = 200;

    @property
    minimapHeight: number = 200;

    private exploredTexture: Texture2D | null = null;
    private currentTexture: Texture2D | null = null;
    private unitsTexture: Texture2D | null = null;

    private mapWidth = 100;
    private mapHeight = 100;

    init(mapWidth: number, mapHeight: number): void {
        this.mapWidth = mapWidth;
        this.mapHeight = mapHeight;

        this.initTextures();

        this.node.getComponent(UITransform)?.setContentSize(this.minimapWidth, this.minimapHeight);
        this.viewIndicator.getComponent(UITransform)?.setContentSize(50, 50);
    }

    private initTextures(): void {
        const width = this.mapWidth;
        const height = this.mapHeight;

        const exploredPixels = new Uint8ClampedArray(width * height * 4);
        const exploredData = new Uint8Array(exploredPixels.buffer);
        const exploredImage = new ImageAsset();
        exploredImage.reset({
            _data: exploredData,
            width: width,
            height: height,
            format: Texture2D.PixelFormat.RGBA8888,
        });
        this.exploredTexture = new Texture2D();
        this.exploredTexture.image = exploredImage;
        this.exploredTexture.setFilters(Texture2D.Filter.LINEAR, Texture2D.Filter.LINEAR);
        const exploredFrame = new SpriteFrame();
        exploredFrame.texture = this.exploredTexture;
        this.exploredLayer.spriteFrame = exploredFrame;
        this.exploredLayer.getComponent(UITransform)?.setContentSize(this.minimapWidth, this.minimapHeight);

        const currentPixels = new Uint8ClampedArray(width * height * 4);
        const currentData = new Uint8Array(currentPixels.buffer);
        const currentImage = new ImageAsset();
        currentImage.reset({
            _data: currentData,
            width: width,
            height: height,
            format: Texture2D.PixelFormat.RGBA8888,
        });
        this.currentTexture = new Texture2D();
        this.currentTexture.image = currentImage;
        this.currentTexture.setFilters(Texture2D.Filter.LINEAR, Texture2D.Filter.LINEAR);
        const currentFrame = new SpriteFrame();
        currentFrame.texture = this.currentTexture;
        this.currentVisionLayer.spriteFrame = currentFrame;
        this.currentVisionLayer.getComponent(UITransform)?.setContentSize(this.minimapWidth, this.minimapHeight);

        const unitsPixels = new Uint8ClampedArray(width * height * 4);
        const unitsData = new Uint8Array(unitsPixels.buffer);
        const unitsImage = new ImageAsset();
        unitsImage.reset({
            _data: unitsData,
            width: width,
            height: height,
            format: Texture2D.PixelFormat.RGBA8888,
        });
        this.unitsTexture = new Texture2D();
        this.unitsTexture.image = unitsImage;
        this.unitsTexture.setFilters(Texture2D.Filter.NEAREST, Texture2D.Filter.NEAREST);
        const unitsFrame = new SpriteFrame();
        unitsFrame.texture = this.unitsTexture;
        this.unitsLayer.spriteFrame = unitsFrame;
        this.unitsLayer.getComponent(UITransform)?.setContentSize(this.minimapWidth, this.minimapHeight);
    }

    updateFog(): void {
        if (!this.fogOfWar || !this.exploredTexture || !this.currentTexture) return;

        const data = this.fogOfWar.getMinimapData();

        const exploredData = new Uint8Array(data.explored.buffer);
        this.exploredTexture.uploadData(exploredData);

        const currentData = new Uint8Array(data.current.buffer);
        this.currentTexture.uploadData(currentData);
    }

    updateUnits(units: UnitInfo[], playerTeam: number): void {
        if (!this.unitsTexture) return;

        const width = this.mapWidth;
        const height = this.mapHeight;
        const pixels = new Uint8ClampedArray(width * height * 4);

        for (const unit of units) {
            const x = Math.floor(unit.x);
            const y = Math.floor(unit.y);

            if (x < 0 || x >= width || y < 0 || y >= height) continue;

            const fogState = this.fogOfWar.getFogState(x, y);
            if (fogState === 0) continue;

            const idx = (y * width + x) * 4;

            if (unit.team === playerTeam) {
                pixels[idx] = 0;
                pixels[idx + 1] = 150;
                pixels[idx + 2] = 255;
            } else {
                pixels[idx] = 255;
                pixels[idx + 1] = 50;
                pixels[idx + 2] = 50;
            }
            pixels[idx + 3] = 255;
        }

        const data = new Uint8Array(pixels.buffer);
        this.unitsTexture.uploadData(data);
    }

    updateViewIndicator(cameraWorldPos: Vec3, cameraWidth: number, cameraHeight: number): void {
        if (!this.fogOfWar) return;

        const tilePos = this.fogOfWar.worldToTile(cameraWorldPos);

        const indicatorX = (tilePos.x / this.mapWidth - 0.5) * this.minimapWidth;
        const indicatorY = (tilePos.y / this.mapHeight - 0.5) * this.minimapHeight;

        this.viewIndicator.setPosition(new Vec3(indicatorX, indicatorY, 0));

        const indicatorWidth = (cameraWidth / this.fogOfWar['tileSize'] / this.mapWidth) * this.minimapWidth;
        const indicatorHeight = (cameraHeight / this.fogOfWar['tileSize'] / this.mapHeight) * this.minimapHeight;
        this.viewIndicator.getComponent(UITransform)?.setContentSize(indicatorWidth, indicatorHeight);
    }

    minimapToWorld(minimapPos: Vec2): Vec3 {
        if (!this.fogOfWar) return Vec3.ZERO;

        const tileX = (minimapPos.x / this.minimapWidth + 0.5) * this.mapWidth;
        const tileY = (minimapPos.y / this.minimapHeight + 0.5) * this.mapHeight;

        return this.fogOfWar.tileToWorld(Math.floor(tileX), Math.floor(tileY));
    }
}
