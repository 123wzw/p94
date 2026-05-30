import { _decorator, Component, Node, Prefab, instantiate, Vec3, Sprite, Color, UITransform, log } from 'cc';
import { UnitInfo, FogState } from './types';
import { FogOfWar } from './FogOfWar';

const { ccclass, property } = _decorator;

@ccclass('UnitManager')
export class UnitManager extends Component {
    @property(Prefab)
    unitPrefab: Prefab = null!;

    @property(FogOfWar)
    fogOfWar: FogOfWar = null!;

    @property
    tileSize: number = 32;

    private units: Map<number, Node> = new Map();
    private unitData: Map<number, UnitInfo> = new Map();
    private playerTeam = 0;

    setPlayerTeam(team: number): void {
        this.playerTeam = team;
    }

    updateUnits(unitsUpdate: UnitInfo[]): void {
        const receivedIds = new Set<number>();

        for (const unitInfo of unitsUpdate) {
            receivedIds.add(unitInfo.id);

            let unitNode = this.units.get(unitInfo.id);
            if (!unitNode) {
                unitNode = this.createUnit(unitInfo);
            }

            this.updateUnit(unitNode, unitInfo);
            this.unitData.set(unitInfo.id, unitInfo);
        }

        for (const [id, node] of this.units) {
            if (!receivedIds.has(id)) {
                node.destroy();
                this.units.delete(id);
                this.unitData.delete(id);
            }
        }
    }

    private createUnit(unitInfo: UnitInfo): Node {
        const node = instantiate(this.unitPrefab);
        node.parent = this.node;
        node.name = `Unit_${unitInfo.id}`;

        const uiTransform = node.getComponent(UITransform);
        if (uiTransform) {
            uiTransform.setContentSize(this.tileSize * 0.8, this.tileSize * 0.8);
        }

        this.units.set(unitInfo.id, node);
        return node;
    }

    private updateUnit(node: Node, unitInfo: UnitInfo): void {
        const worldPos = this.tileToWorld(unitInfo.x, unitInfo.y);
        node.setPosition(worldPos);

        const sprite = node.getComponent(Sprite);
        if (sprite) {
            const color = this.getUnitColor(unitInfo);
            sprite.color = color;
        }

        const tileX = Math.floor(unitInfo.x);
        const tileY = Math.floor(unitInfo.y);
        const fogState = this.fogOfWar.getFogState(tileX, tileY);

        if (fogState === FogState.VISIBLE) {
            node.active = true;
            node.opacity = 255;
        } else if (fogState === FogState.EXPLORED && unitInfo.visible) {
            node.active = true;
            node.opacity = 120;
        } else {
            node.active = false;
        }
    }

    private getUnitColor(unitInfo: UnitInfo): Color {
        if (unitInfo.team === this.playerTeam) {
            return new Color(80, 180, 255, 255);
        } else {
            return new Color(255, 80, 80, 255);
        }
    }

    tileToWorld(x: number, y: number): Vec3 {
        const mapWidth = this.fogOfWar ? this.fogOfWar['mapWidth'] : 100;
        const mapHeight = this.fogOfWar ? this.fogOfWar['mapHeight'] : 100;
        const size = this.tileSize;

        const worldX = (x + 0.5) * size - (mapWidth * size) / 2;
        const worldY = (y + 0.5) * size - (mapHeight * size) / 2;
        return new Vec3(worldX, worldY, 0);
    }

    getSelectedUnit(worldPos: Vec3): number | null {
        let closestUnit: number | null = null;
        let closestDist = Infinity;

        for (const [id, node] of this.units) {
            const unitData = this.unitData.get(id);
            if (!unitData || unitData.team !== this.playerTeam) continue;

            const unitPos = node.position;
            const dist = Vec3.distance(unitPos, worldPos);

            if (dist < this.tileSize && dist < closestDist) {
                const tileX = Math.floor(unitData.x);
                const tileY = Math.floor(unitData.y);
                const fogState = this.fogOfWar.getFogState(tileX, tileY);

                if (fogState === FogState.VISIBLE) {
                    closestDist = dist;
                    closestUnit = id;
                }
            }
        }

        return closestUnit;
    }

    highlightUnit(unitId: number | null): void {
        for (const [id, node] of this.units) {
            const sprite = node.getComponent(Sprite);
            if (!sprite) continue;

            const unitData = this.unitData.get(id);
            if (!unitData) continue;

            if (id === unitId) {
                sprite.color = new Color(255, 255, 80, 255);
            } else {
                sprite.color = this.getUnitColor(unitData);
            }
        }
    }

    getAllUnits(): UnitInfo[] {
        return Array.from(this.unitData.values());
    }

    getUnitData(unitId: number): UnitInfo | undefined {
        return this.unitData.get(unitId);
    }
}
