# RTS 战雾与视野同步系统

一个完整的RTS游戏战雾（Fog of War）和视野同步系统实现，包含Go服务端和Cocos Creator客户端。

## 系统架构

### 服务端 (Go)
- **WebSocket通信**：使用 gorilla/websocket 实现高性能实时通信
- **视野计算引擎**：BFS + Bresenham视线算法，支持200+单位并行计算
- **位掩码优化**：使用uint64数组存储视野状态，内存高效
- **多线程计算**：Worker池并行处理单位视野计算
- **TileDB存储**：地图数据和玩家探索进度持久化（默认使用文件存储作为后备）
- **增量更新**：只同步有变化的玩家视野数据

### 客户端 (Cocos Creator)
- **三层战雾渲染**：
  - 未探索区域：完全黑色
  - 已探索但不可见：灰色半透明
  - 当前可见：正常颜色
- **动态纹理更新**：使用Texture2D.uploadData高效更新战雾
- **小地图系统**：实时显示战雾、单位位置、视野指示器
- **单位管理**：根据视野状态显示/隐藏敌方单位
- **相机控制**：支持鼠标拖拽、键盘WASD、触屏滑动

## 目录结构

```
p94/
├── server/                          # Go服务端
│   ├── main.go                      # 服务入口
│   ├── go.mod
│   ├── internal/
│   │   ├── game/
│   │   │   ├── map.go               # 网格化地图
│   │   │   ├── unit.go              # 单位管理器
│   │   │   ├── vision.go            # 视野计算引擎
│   │   │   ├── state.go             # 游戏状态管理
│   │   │   └── vision_test.go       # 性能测试
│   │   ├── network/
│   │   │   ├── hub.go               # WebSocket Hub
│   │   │   └── client.go            # 客户端连接
│   │   └── storage/
│   │       └── tiledb.go            # TileDB存储层
│   └── cmd/
│       └── stress_test/
│           └── main.go              # 压力测试工具
└── client/                          # Cocos Creator客户端
    ├── package.json
    ├── tsconfig.json
    └── assets/
        └── scripts/
            ├── types.ts             # 类型定义
            ├── NetworkManager.ts    # WebSocket网络层
            ├── FogOfWar.ts          # 战雾渲染系统
            ├── MapRenderer.ts       # 地图渲染
            ├── UnitManager.ts       # 单位管理
            ├── Minimap.ts           # 小地图
            └── GameController.ts    # 主游戏控制器
```

## 核心技术实现

### 视野计算算法
1. **BFS扩展**：从单位位置开始8方向BFS遍历
2. **距离计算**：考虑对角线移动的距离惩罚(1.4倍)
3. **视线检测**：Bresenham直线算法检查视线是否被遮挡
4. **障碍物处理**：岩石和森林会阻挡视线和移动

### 性能优化
- **位掩码存储**：每64个格子用一个uint64存储，内存占用减少98%
- **对象池**：VisionMask对象复用，避免频繁GC
- **并行计算**：4个Worker goroutine同时计算单位视野
- **增量同步**：每100ms只更新有变化的玩家
- **按队共享**：同队伍共享视野计算结果

### 战雾渲染
- 双层Sprite实现：exploredLayer(已探索灰色) + fogLayer(未探索黑色)
- 每帧使用Texture2D.uploadData更新像素数据
- NEAREST过滤保持像素风格

## 快速开始

### 启动服务端
```bash
cd server
go mod tidy
go run main.go
```

服务启动在 `ws://localhost:8080/ws`

### 运行压力测试
```bash
# 测试200单位性能
go test -bench=. -benchmem ./internal/game/

# 运行完整压力测试
go run cmd/stress_test/main.go -units 200 -duration 60s
```

### 客户端操作
- **WASD/方向键**：移动相机
- **鼠标拖拽**：平移地图
- **点击单位**：选中单位
- **点击地图**：移动选中单位
- **按1键**：添加190个单位进行压力测试
- **点击小地图**：快速跳转位置
- **ESC**：取消选中

## 消息协议

### 客户端 -> 服务端
```json
// 加入游戏
{"type":"join","payload":{"player_id":"player1","team":1}}

// 移动单位
{"type":"move_unit","payload":{"unit_id":1,"x":50.5,"y":30.2}}

// 添加单位
{"type":"add_units","payload":{"count":200}}
```

### 服务端 -> 客户端
```json
// 地图信息
{"type":"map_info","payload":{"width":100,"height":100,"tile_size":32,"tiles":[...]}}

// 视野更新
{"type":"vision_update","payload":{
  "width":100,"height":100,
  "explored":[0,1,1,...],
  "current":[0,1,0,...]
}}

// 单位更新
{"type":"units_update","payload":{"units":[
  {"id":1,"team":1,"x":10.5,"y":10.0,"sight_radius":8,"visible":true}
]}}
```

## 性能指标

- 200单位视野计算：< 5ms/帧
- 视野同步频率：10Hz (100ms)
- 单条视野消息大小：~10KB (100x100地图)
- 支持并发玩家数：100+

## 扩展建议

1. **视野更新优化**：使用RLE压缩视野数据
2. **层级细节**：远处战雾使用更低分辨率
3. **视野共享**：盟友间实时共享视野
4. **动态障碍**：可破坏障碍物的视野更新
5. **预测系统**：客户端预测减少延迟感
