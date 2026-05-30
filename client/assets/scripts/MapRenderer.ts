import { _decorator, Component, Sprite, UITransform, Texture2D, ImageAsset, SpriteFrame, Color, Vec3 } from 'cc';
import { TileType, MapInfo } from './types';

const { ccclass, property } = _decorator;

@ccclass('MapRenderer')
export class MapRenderer extends Component {
    @property(Sprite)
    mapSprite: Sprite = null!;

    @property
    tileSize: number = 32;

    private mapTexture: Texture2D | null = null;
    private mapPixels: Uint8ClampedArray | null = null;
    private mapData: Uint8Array | null = null;

    private mapWidth = 0;
    private mapHeight = 0;
    private tiles: number[] = [];

    private tileColors: { [key: number]: Color } = {
        [TileType.GRASS]: new Color(80, 140, 80, 255),
        [TileType.WATER]: new Color(60, 100, 180, 255),
        [TileType.FOREST]: new Color(50, 100, 50, 255),
        [TileType.ROCK]: new Color(120, 120, 120, 255),
    };

    init(mapInfo: MapInfo): void {
        this.mapWidth = mapInfo.width;
        this.mapHeight = mapInfo.height;
        this.tileSize = mapInfo.tile_size;
        this.tiles = mapInfo.tiles;

        this.renderMap();
    }

    private renderMap(): void {
        const pixelWidth = this.mapWidth;
        const pixelHeight = this.mapHeight;

        this.mapPixels = new Uint8ClampedArray(pixelWidth * pixelHeight * 4);

        for (let y = 0; y < this.mapHeight; y++) {
            for (let x = 0; x < this.mapWidth; x++) {
                const tileIdx = y * this.mapWidth + x;
                const pixelIdx = tileIdx * 4;
                const tileType = this.tiles[tileIdx];
                const color = this.tileColors[tileType] || this.tileColors[TileType.GRASS];

                this.mapPixels[pixelIdx] = color.r;
                this.mapPixels[pixelIdx + 1] = color.g;
                this.mapPixels[pixelIdx + 2] = color.b;
                this.mapPixels[pixelIdx + 3] = color.a;
            }
        }

        this.mapData = new Uint8Array(this.mapPixels.buffer);

        const mapImage = new ImageAsset();
        mapImage.reset({
            _data: this.mapData,
            width: pixelWidth,
            height: pixelHeight,
            format: Texture2D.PixelFormat.RGBA8888,
        });

        this.mapTexture = new Texture2D();
        this.mapTexture.image = mapImage;
        this.mapTexture.setFilters(Texture2D.Filter.NEAREST, Texture2D.Filter.NEAREST);

        const spriteFrame = new SpriteFrame();
        spriteFrame.texture = this.mapTexture;
        this.mapSprite.spriteFrame = spriteFrame;

        this.mapSprite.getComponent(UITransform)?.setContentSize(
            this.mapWidth * this.tileSize,
            this.mapHeight * this.tileSize
        );

        this.node.getComponent(UITransform)?.setContentSize(
            this.mapWidth * this.tileSize,
            this.mapHeight * this.tileSize
        );
    }

    getTileType(x: number, y: number): TileType {
        if (x < 0 || x >= this.mapWidth || y < 0 || y >= this.mapHeight) {
            return TileType.ROCK;
        }
        return this.tiles[y * this.mapWidth + x];
    }

    isWalkable(x: number, y: number): boolean {
        const type = this.getTileType(x, y);
        return type !== TileType.WATER && type !== TileType.ROCK;
    }
}
