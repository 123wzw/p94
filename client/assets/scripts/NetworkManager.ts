import { _decorator, Component, log, error } from 'cc';
import { Message, MessageType, JoinRequest, MoveUnitRequest, VisionUpdate, UnitsUpdate, MapInfo } from './types';

const { ccclass } = _decorator;

@ccclass('NetworkManager')
export class NetworkManager extends Component {
    private ws: WebSocket | null = null;
    private reconnectAttempts = 0;
    private maxReconnectAttempts = 5;
    private reconnectDelay = 2000;
    private isManualClose = false;

    public onMessage: ((type: MessageType, payload: any) => void) | null = null;
    public onConnected: (() => void) | null = null;
    public onDisconnected: (() => void) | null = null;

    private serverUrl = 'ws://localhost:8080/ws';

    connect(playerId: string, team: number): void {
        this.isManualClose = false;
        this.doConnect(playerId, team);
    }

    private doConnect(playerId: string, team: number): void {
        try {
            this.ws = new WebSocket(this.serverUrl);
            this.ws.binaryType = 'arraybuffer';

            this.ws.onopen = () => {
                log('WebSocket connected');
                this.reconnectAttempts = 0;
                this.sendJoin(playerId, team);
                if (this.onConnected) {
                    this.onConnected();
                }
            };

            this.ws.onmessage = (event) => {
                try {
                    const message: Message = JSON.parse(event.data);
                    if (this.onMessage) {
                        this.onMessage(message.type, message.payload);
                    }
                } catch (e) {
                    error('Failed to parse message:', e);
                }
            };

            this.ws.onerror = (error) => {
                error('WebSocket error:', error);
            };

            this.ws.onclose = () => {
                log('WebSocket disconnected');
                if (this.onDisconnected) {
                    this.onDisconnected();
                }
                if (!this.isManualClose && this.reconnectAttempts < this.maxReconnectAttempts) {
                    this.reconnectAttempts++;
                    log(`Reconnecting... attempt ${this.reconnectAttempts}`);
                    setTimeout(() => {
                        this.doConnect(playerId, team);
                    }, this.reconnectDelay);
                }
            };
        } catch (e) {
            error('Failed to create WebSocket:', e);
        }
    }

    disconnect(): void {
        this.isManualClose = true;
        if (this.ws) {
            this.ws.close();
            this.ws = null;
        }
    }

    private send(type: MessageType, payload: any): void {
        if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
            error('WebSocket not connected');
            return;
        }

        const message: Message = { type, payload };
        this.ws.send(JSON.stringify(message));
    }

    sendJoin(playerId: string, team: number): void {
        const payload: JoinRequest = { player_id: playerId, team };
        this.send(MessageType.JOIN, payload);
    }

    sendMoveUnit(unitId: number, x: number, y: number): void {
        const payload: MoveUnitRequest = { unit_id: unitId, x, y };
        this.send(MessageType.MOVE_UNIT, payload);
    }

    sendAddUnits(count: number): void {
        this.send(MessageType.ADD_UNITS, { count });
    }

    sendPing(): void {
        this.send(MessageType.PING, {});
    }

    isConnected(): boolean {
        return this.ws !== null && this.ws.readyState === WebSocket.OPEN;
    }
}
