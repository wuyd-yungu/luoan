# 业务协议表

> 自动生成，勿手改。源文件：`api/proto/**/*.proto`；重新生成：`make proto-doc`。
> 客户端配合：用同版本 proto 生成代码后，按下表协议号（帧头 `cmd`）与结构体（body）收发。

## battle.v1（api/proto/battle/v1/battle.proto）

### 协议号（帧头 cmd）

| Cmd | 值 | 说明 |
| --- | --- | --- |
| CMD_UNSPECIFIED | 0 |  |
| CMD_BATTLE_ENTER | 1 | 进入战斗 |
| CMD_BATTLE_MOVE | 2 | 移动同步 |

### 消息结构（body 内容）

**BattleEnterReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| battle_id | `int64` | 战场号：同号玩家在同一场 |

**BattleMoveReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| battle_id | `int64` | 战场号 |
| x | `int32` | 目标 x |
| y | `int32` | 目标 y |

**BattleEnterResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `int32` | 0 成功 |
| msg | `string` | 提示信息 |
| battle_id | `int64` | 所在战场 |
| member_count | `int32` | 战场当前人数 |

**BattleMoveResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `int32` | 0 成功 |
| msg | `string` | 提示信息 |
| battle_id | `int64` | 所在战场 |
| x | `int32` | 当前位置 x |
| y | `int32` | 当前位置 y |

**BattlePushMove**（Notify）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| battle_id | `int64` | 战场号 |
| player_id | `int64` | 移动者玩家 ID |
| x | `int32` | 目标 x |
| y | `int32` | 目标 y |

## chat.v1（api/proto/chat/v1/chat.proto）

### 协议号（帧头 cmd）

| Cmd | 值 | 说明 |
| --- | --- | --- |
| CMD_UNSPECIFIED | 0 |  |
| CMD_CHAT_SEND | 1 | 发消息（广播给同房间在线玩家） |
| CMD_CHAT_JOIN | 2 | 加入房间 |

### 消息结构（body 内容）

**ChatJoinReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| room_id | `int64` | 房间号 |

**ChatSendReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| room_id | `int64` | 房间号 |
| text | `string` | 消息内容 |

**ChatJoinResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `int32` | 0 成功 |
| msg | `string` | 提示信息 |
| room_id | `int64` | 所在房间 |
| members | `int32` | 房间当前人数 |

**ChatSendResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `int32` | 0 成功 |
| msg | `string` | 提示信息 |
| room_id | `int64` | 所在房间 |

**ChatPushMsg**（Notify）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| room_id | `int64` | 房间号 |
| player_id | `int64` | 发送者玩家 ID |
| name | `string` | 发送者玩家名（来自玩家档案） |
| text | `string` | 消息内容 |

## common（api/proto/gate/v1/gate.proto）

### 枚举 ServerType

| ServerType | 值 | 说明 |
| --- | --- | --- |
| SERVER_TYPE_UNKNOWN | 0 |  |
| SERVER_TYPE_LOGIC | 1 |  |
| SERVER_TYPE_CHAT | 2 |  |
| SERVER_TYPE_BATTLE | 3 |  |
| SERVER_TYPE_LOGIN | 4 |  |

### 枚举 MsgType

| MsgType | 值 | 说明 |
| --- | --- | --- |
| MSG_TYPE_UNKNOWN | 0 |  |
| MSG_TYPE_TO_SERVICE | 1 |  |
| MSG_TYPE_TO_CLIENT | 2 |  |
| MSG_TYPE_PING | 3 | 心跳 |
| MSG_TYPE_PONG | 4 | 心跳回包 |

### 消息结构（body 内容）

**GatePushReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| player_id | `int64` | 目标玩家 ID（gate 按会话绑定推送） |
| cmd | `uint32` | 协议号（原样带到客户端帧，客户端据此匹配） |
| body | `bytes` | 业务消息体 |

**GatePushResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| error_code | `int32` | 0 成功；非 0 失败（如玩家不在线） |
| msg | `string` | 提示信息 |

**GateClientMsg**（Frame）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| version | `uint32` |  |
| seq | `string` |  |
| msg_type | `MsgType` |  |
| player_id | `int64` |  |
| body | `bytes` |  |
| target_server | `ServerType` | 路由目标服务：LOGIC/CHAT/BATTLE/LOGIN |
| error_code | `int32` | 0 成功；非 0 表示网关/转发错误 |
| token | `string` | 登录后携带：gate 据此校验长连接合法性 |
| cmd | `uint32` | 协议号：服务内业务协议标识，由各后端服务自己定义与分发 |

**GateToBackend**（Frame）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| version | `uint32` |  |
| seq | `string` | 请求序列号，后端回包原样带回，用于关联 |
| player_id | `int64` | 由 gate 以会话绑定为准填充，不信任客户端传值 |
| body | `bytes` | 原始业务消息体 |
| cmd | `uint32` | 协议号：后端据此找到对应业务实现 |

**BackendToGate**（Frame）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| seq | `string` | 对应请求的 seq |
| player_id | `int64` | 路由回客户端的依据 |
| msg_type | `MsgType` | 回包类型，一般 TO_CLIENT |
| body | `bytes` | 业务回包体 |
| error_code | `int32` | 统一错误码，0 表示成功 |
| cmd | `uint32` | 协议号：原样带回，客户端据此匹配响应 |

## logic.v1（api/proto/logic/v1/logic.proto）

### 协议号（帧头 cmd）

| Cmd | 值 | 说明 |
| --- | --- | --- |
| CMD_UNSPECIFIED | 0 |  |
| CMD_PLAYER_INFO | 1 | 玩家信息 |
| CMD_ECHO | 2 | 通用回显（调试） |
| CMD_PROBE | 3 | 链路探测：gate->logic 链路验证 |
| CMD_ENTER_GAME | 4 | 进入游戏：登录后发送，logic 加载玩家数据到内存 |

### 消息结构（body 内容）

**PlayerInfoReq**（Req）

（无字段）

**EchoReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| text | `string` | 待回显内容 |

**ProbeReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| body | `string` | 探测内容，任意字符串 |

**EnterGameReq**（Req）

（无字段）

**PlayerInfoResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| player_id | `int64` | 玩家 ID |
| name | `string` | 玩家名（内存数据） |
| level | `int32` | 等级（内存数据） |
| info | `string` | 玩家信息描述 |

**EchoResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| echo | `string` | 原样回显内容 |

**ProbeResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `int32` | 0 成功 |
| msg | `string` | 提示信息 |
| body | `string` | 原样带回探测内容 |

**EnterGameResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `int32` | 0 成功 |
| msg | `string` | 提示信息 |
| player_id | `int64` | 玩家 ID |
| name | `string` | 玩家名 |
| level | `int32` | 等级 |

## login.v1（api/proto/login/v1/login.proto）

### 协议号（帧头 cmd）

| Cmd | 值 | 说明 |
| --- | --- | --- |
| CMD_UNSPECIFIED | 0 |  |
| CMD_LOGIN | 1 | 账号密码登录 |

### 消息结构（body 内容）

**LoginReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| account | `string` | 账号 |
| pwd | `string` | 密码 |

**LoginResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `int32` | 0 成功；非 0 失败 |
| msg | `string` | 提示信息 |
| player_id | `int64` | 玩家 ID（code=0 时有效） |
| token | `string` | JWT，后续消息帧头 token 字段携带（code=0 时有效） |

