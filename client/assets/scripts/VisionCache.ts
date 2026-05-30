import { _decorator, log, error } from 'cc';

const { ccclass } = _decorator;

const CACHE_KEY_PREFIX = 'fow_vision_';
const CACHE_VERSION_KEY = 'fow_cache_version';
const CACHE_META_PREFIX = 'fow_meta_';

@ccclass('VisionCache')
export class VisionCache {
    private useIndexedDB: boolean = false;
    private db: IDBDatabase | null = null;
    private dbReady: boolean = false;

    static readonly STORAGE_TYPE_LOCAL = 0;
    static readonly STORAGE_TYPE_INDEXED_DB = 1;

    async init(storageType: number = VisionCache.STORAGE_TYPE_INDEXED_DB): Promise<void> {
        if (storageType === VisionCache.STORAGE_TYPE_INDEXED_DB && typeof indexedDB !== 'undefined') {
            try {
                this.db = await this.openDB();
                this.useIndexedDB = true;
                this.dbReady = true;
                log('[VisionCache] Using IndexedDB for vision cache');
            } catch (e) {
                log('[VisionCache] IndexedDB not available, falling back to localStorage');
                this.useIndexedDB = false;
                this.dbReady = true;
            }
        } else {
            this.useIndexedDB = false;
            this.dbReady = true;
            log('[VisionCache] Using localStorage for vision cache');
        }
    }

    private openDB(): Promise<IDBDatabase> {
        return new Promise((resolve, reject) => {
            const request = indexedDB.open('FogOfWarCache', 1);

            request.onupgradeneeded = (event: any) => {
                const db = event.target.result;
                if (!db.objectStoreNames.contains('explored')) {
                    db.createObjectStore('explored', { keyPath: 'playerId' });
                }
                if (!db.objectStoreNames.contains('meta')) {
                    db.createObjectStore('meta', { keyPath: 'playerId' });
                }
            };

            request.onsuccess = (event: any) => {
                resolve(event.target.result);
            };

            request.onerror = (event: any) => {
                reject(event.target.error);
            };
        });
    }

    async saveExplored(playerId: string, explored: number[], width: number, height: number, version: number): Promise<void> {
        if (!this.dbReady) return;

        const meta = {
            playerId,
            width,
            height,
            version,
            timestamp: Date.now(),
        };

        if (this.useIndexedDB && this.db) {
            try {
                const tx = this.db.transaction(['explored', 'meta'], 'readwrite');
                const exploredStore = tx.objectStore('explored');
                const metaStore = tx.objectStore('meta');

                exploredStore.put({
                    playerId,
                    data: this.compressExplored(explored),
                    width,
                    height,
                });

                metaStore.put(meta);

                await new Promise<void>((resolve, reject) => {
                    tx.oncomplete = () => resolve();
                    tx.onerror = (e: any) => reject(e.target.error);
                });

                log(`[VisionCache] Saved explored data for ${playerId}, version ${version}`);
            } catch (e) {
                error('[VisionCache] Failed to save to IndexedDB:', e);
            }
        } else {
            try {
                const compressed = this.compressExplored(explored);
                localStorage.setItem(CACHE_KEY_PREFIX + playerId, compressed);
                localStorage.setItem(CACHE_META_PREFIX + playerId, JSON.stringify(meta));
                log(`[VisionCache] Saved explored data to localStorage for ${playerId}`);
            } catch (e) {
                error('[VisionCache] Failed to save to localStorage:', e);
            }
        }
    }

    async loadExplored(playerId: string): Promise<{ explored: number[]; width: number; height: number; version: number } | null> {
        if (!this.dbReady) return null;

        if (this.useIndexedDB && this.db) {
            try {
                const tx = this.db.transaction(['explored', 'meta'], 'readonly');
                const exploredStore = tx.objectStore('explored');
                const metaStore = tx.objectStore('meta');

                const exploredReq = exploredStore.get(playerId);
                const metaReq = metaStore.get(playerId);

                const [exploredResult, metaResult] = await Promise.all([
                    new Promise<any>((resolve, reject) => {
                        exploredReq.onsuccess = () => resolve(exploredReq.result);
                        exploredReq.onerror = (e: any) => reject(e.target.error);
                    }),
                    new Promise<any>((resolve, reject) => {
                        metaReq.onsuccess = () => resolve(metaReq.result);
                        metaReq.onerror = (e: any) => reject(e.target.error);
                    }),
                ]);

                if (exploredResult && metaResult) {
                    const decompressed = this.decompressExplored(exploredResult.data, metaResult.width * metaResult.height);
                    log(`[VisionCache] Loaded explored data for ${playerId}, version ${metaResult.version}`);
                    return {
                        explored: decompressed,
                        width: metaResult.width,
                        height: metaResult.height,
                        version: metaResult.version,
                    };
                }
            } catch (e) {
                error('[VisionCache] Failed to load from IndexedDB:', e);
            }
        } else {
            try {
                const data = localStorage.getItem(CACHE_KEY_PREFIX + playerId);
                const metaStr = localStorage.getItem(CACHE_META_PREFIX + playerId);

                if (data && metaStr) {
                    const meta = JSON.parse(metaStr);
                    const decompressed = this.decompressExplored(data, meta.width * meta.height);
                    log(`[VisionCache] Loaded explored data from localStorage for ${playerId}`);
                    return {
                        explored: decompressed,
                        width: meta.width,
                        height: meta.height,
                        version: meta.version,
                    };
                }
            } catch (e) {
                error('[VisionCache] Failed to load from localStorage:', e);
            }
        }

        return null;
    }

    async clearCache(playerId: string): Promise<void> {
        if (this.useIndexedDB && this.db) {
            const tx = this.db.transaction(['explored', 'meta'], 'readwrite');
            tx.objectStore('explored').delete(playerId);
            tx.objectStore('meta').delete(playerId);
        } else {
            localStorage.removeItem(CACHE_KEY_PREFIX + playerId);
            localStorage.removeItem(CACHE_META_PREFIX + playerId);
        }
    }

    private compressExplored(data: number[]): string {
        const byteArr = new Uint8Array(data.length);
        for (let i = 0; i < data.length; i++) {
            byteArr[i] = data[i] === 1 ? 1 : 0;
        }

        const bitLen = Math.ceil(data.length / 8);
        const bits = new Uint8Array(bitLen);
        for (let i = 0; i < data.length; i++) {
            if (byteArr[i]) {
                bits[i >> 3] |= 1 << (i & 7);
            }
        }

        let binary = '';
        for (let i = 0; i < bits.length; i++) {
            binary += String.fromCharCode(bits[i]);
        }
        return btoa(binary);
    }

    private decompressExplored(compressed: string, totalTiles: number): number[] {
        const binary = atob(compressed);
        const bits = new Uint8Array(binary.length);
        for (let i = 0; i < binary.length; i++) {
            bits[i] = binary.charCodeAt(i);
        }

        const result = new Array<number>(totalTiles);
        for (let i = 0; i < totalTiles; i++) {
            const byteIdx = i >> 3;
            const bitIdx = i & 7;
            result[i] = (byteIdx < bits.length && (bits[byteIdx] & (1 << bitIdx))) ? 1 : 0;
        }
        return result;
    }
}
