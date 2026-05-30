import { _decorator, Component, Vec3, math } from 'cc';

const { ccclass, property } = _decorator;

@ccclass('CameraAnimator')
export class CameraAnimator extends Component {
    @property
    flySpeed: number = 800;

    @property
    smoothing: number = 0.08;

    private isFlying: boolean = false;
    private targetPosition: Vec3 = new Vec3();
    private startPosition: Vec3 = new Vec3();
    private flyProgress: number = 0;
    private flyDistance: number = 0;

    private interrupted: boolean = false;

    get IsFlying(): boolean {
        return this.isFlying;
    }

    flyTo(target: Vec3): void {
        this.startPosition.set(this.node.position);
        this.targetPosition.set(target.x, target.y, this.node.position.z);
        this.flyDistance = Vec3.distance(
            new Vec3(this.startPosition.x, this.startPosition.y, 0),
            new Vec3(this.targetPosition.x, this.targetPosition.y, 0)
        );

        if (this.flyDistance < 1) {
            this.isFlying = false;
            return;
        }

        this.flyProgress = 0;
        this.isFlying = true;
        this.interrupted = false;
    }

    interrupt(): void {
        if (this.isFlying) {
            this.interrupted = true;
            this.isFlying = false;
        }
    }

    update(deltaTime: number): void {
        if (!this.isFlying) return;

        if (this.flyDistance <= 0) {
            this.isFlying = false;
            return;
        }

        const speed = this.flySpeed / this.flyDistance;
        this.flyProgress += speed * deltaTime;

        if (this.flyProgress >= 1.0) {
            this.flyProgress = 1.0;
            this.isFlying = false;
        }

        const t = this.easeInOutCubic(this.flyProgress);

        const newX = this.startPosition.x + (this.targetPosition.x - this.startPosition.x) * t;
        const newY = this.startPosition.y + (this.targetPosition.y - this.startPosition.y) * t;

        this.node.setPosition(new Vec3(newX, newY, this.node.position.z));
    }

    private easeInOutCubic(t: number): number {
        if (t < 0.5) {
            return 4 * t * t * t;
        } else {
            return 1 - Math.pow(-2 * t + 2, 3) / 2;
        }
    }
}
