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
| code | `Code` | 业务码：0 成功 |
| msg | `string` | 提示信息 |
| battle_id | `int64` | 所在战场 |
| member_count | `int32` | 战场当前人数 |

**BattleMoveResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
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
| code | `Code` | 业务码：0 成功 |
| msg | `string` | 提示信息 |
| room_id | `int64` | 所在房间 |
| members | `int32` | 房间当前人数 |

**ChatSendResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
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
| MSG_TYPE_REQ | 1 | 请求：客户端 -> 服务端 |
| MSG_TYPE_RESP | 2 | 响应：服务端 -> 客户端，对应某个请求（cmd 与请求一致） |
| MSG_TYPE_NOTIFY | 3 | 通知：服务端主动 -> 客户端，无对应请求 |
| MSG_TYPE_PING | 4 | 心跳 |
| MSG_TYPE_PONG | 5 | 心跳回包 |

### 消息结构（body 内容）

**KickPlayerReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| player_id | `int64` | 断线的玩家 ID |

**GatePushReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| player_id | `int64` | 目标玩家 ID（gate 按会话绑定推送） |
| cmd | `uint32` | 协议号（原样带到客户端帧，客户端据此匹配） |
| body | `bytes` | 业务消息体 |
| msg_type | `MsgType` | RESP（请求响应）/ NOTIFY（主动通知）；gate 原样透传到客户端帧 |
| seq | `string` | 请求上下文标识（transId）：RESP 推送时原样带回客户端帧，便于请求-响应匹配 |

**KickPlayerResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| error_code | `int32` | 0 成功；非 0 失败 |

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
| CMD_PLAYER_INFO | 1 | 玩家信息（含基础属性与背包） |
| CMD_ECHO | 2 | 通用回显（调试） |
| CMD_PROBE | 3 | 链路探测：gate->logic 链路验证 |
| CMD_ENTER_GAME | 4 | 进入游戏：登录后发送，logic 加载玩家数据到内存 |
| CMD_TASK_LIST | 5 | 任务列表（task 模块注册） |
| CMD_RELOAD_CONFIG | 6 | 配置热刷新（GM）：从 luoan-config 库重载指定表 |
| CMD_BAG_LIST | 11 | 背包列表（bag 模块注册） |
| CMD_ITEM_USE | 12 | 道具使用（bag 模块注册） |
| CMD_ITEM_DISCARD | 13 | 道具销毁（bag 模块注册） |
| CMD_AVATAR_LIST | 21 | 头像列表（appearance 模块注册） |
| CMD_AVATAR_SET | 22 | 设置头像（appearance 模块注册） |
| CMD_FRAME_LIST | 23 | 头像框列表（appearance 模块注册） |
| CMD_FRAME_SET | 24 | 设置头像框（appearance 模块注册） |
| CMD_SKIN_LIST | 25 | 形象列表（appearance 模块注册） |
| CMD_SKIN_SET | 26 | 设置形象（appearance 模块注册） |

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

**BagListReq**（Req）

（无字段）

**TaskListReq**（Req）

（无字段）

**ReloadConfigReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| tables | `repeated string` | 要刷新的表名（item/init_bag/task/level_attr...） |

**ItemUseReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| item_id | `int64` | 道具 ID（item 表） |
| count | `int32` | 使用数量（默认 1） |

**ItemDiscardReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| item_id | `int64` | 道具 ID（item 表） |
| count | `int32` | 销毁数量（默认 1） |

**AvatarListReq**（Req）

（无字段）

**AvatarSetReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| avatar_id | `int64` | 目标头像 ID（必须已拥有） |

**FrameListReq**（Req）

（无字段）

**FrameSetReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| frame_id | `int64` | 目标头像框 ID（必须已拥有） |

**SkinListReq**（Req）

（无字段）

**SkinSetReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| skin_id | `int64` | 目标形象 ID（必须已拥有） |

**PlayerInfoResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
| player_id | `int64` | 玩家 ID |
| name | `string` | 玩家名（内存数据） |
| level | `int32` | 等级（内存数据） |
| info | `string` | 玩家信息描述 |
| bag | `repeated BagItem` | 玩家背包（演示模块化 Service：登录时由 bag 模块 按配置表加载） |
| attack | `int32` | 攻击力（attr 模块 按等级属性表计算） |
| defense | `int32` | 防御力 |
| exp | `int32` | 当前经验 |

**EchoResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
| echo | `string` | 原样回显内容 |

**ProbeResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
| msg | `string` | 提示信息 |
| body | `string` | 原样带回探测内容 |

**EnterGameResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功；非 0 失败 |
| msg | `string` | 提示信息 |
| player_id | `int64` | 玩家 ID |
| name | `string` | 玩家名 |
| level | `int32` | 等级 |

**PlayerAttrResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| level | `int32` | 等级 |
| exp | `int32` | 当前经验 |
| attack | `int32` | 攻击力 |
| defense | `int32` | 防御力 |

**BagListResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
| items | `repeated BagItem` | 背包物品 |

**TaskListResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
| msg | `string` | 提示信息 |
| tasks | `repeated TaskInfo` | 玩家任务（登录时按 task 表加载） |

**ReloadConfigResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功；非 0 失败（如表不存在） |
| msg | `string` | 提示信息 |

**ItemUseResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功；非 0 失败（道具不存在/数量不足） |
| msg | `string` | 提示信息 |
| item_id | `int64` | 道具 ID |
| remain | `int32` | 使用后剩余数量（堆叠为空时返回 0） |

**ItemDiscardResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功；非 0 失败（道具不存在/数量不足） |
| msg | `string` | 提示信息 |
| item_id | `int64` | 道具 ID |
| remain | `int32` | 销毁后剩余数量（堆叠为空时返回 0） |

**AvatarListResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
| equipped | `int64` | 当前穿戴的头像 ID（未穿戴/已过期为 0） |
| owned | `repeated AppearanceItem` | 拥有列表（已过滤过期项） |

**AvatarSetResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功；非 0 失败 |
| avatar_id | `int64` | 设置的 ID（失败也回显，便于客户端定位） |

**FrameListResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
| equipped | `int64` | 当前穿戴的头像框 ID（未穿戴/已过期为 0） |
| owned | `repeated AppearanceItem` | 拥有列表（已过滤过期项） |

**FrameSetResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功；非 0 失败 |
| frame_id | `int64` | 设置的 ID（失败也回显） |

**SkinListResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
| equipped | `int64` | 当前穿戴的形象 ID（未穿戴/已过期为 0） |
| owned | `repeated AppearanceItem` | 拥有列表（已过滤过期项） |

**SkinSetResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功；非 0 失败 |
| skin_id | `int64` | 设置的 ID（失败也回显） |

**AppearanceInfoResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功 |
| avatar_equipped | `int64` | 当前头像 ID |
| avatar_owned | `repeated AppearanceItem` | 头像拥有列表（已过滤过期项） |
| frame_equipped | `int64` | 当前头像框 ID |
| frame_owned | `repeated AppearanceItem` | 头像框拥有列表（已过滤过期项） |
| skin_equipped | `int64` | 当前形象 ID |
| skin_owned | `repeated AppearanceItem` | 形象拥有列表（已过滤过期项） |

**BagItem**（Frame）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| item_id | `int64` | 道具 ID |
| name | `string` | 道具名（来自策划配置表） |
| count | `int32` | 数量 |

**TaskInfo**（Frame）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| task_id | `int64` | 任务 ID（task 表） |
| name | `string` | 任务名（来自配置表） |
| target | `int32` | 目标值（来自配置表） |
| progress | `int32` | 当前进度 |
| state | `int32` | 状态：0 未接 1 进行中 2 已完成未领 3 已领奖 |
| reward_item_id | `int64` | 奖励道具 ID |
| reward_count | `int32` | 奖励数量 |

**AppearanceItem**（Frame）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | `int64` | 资源 ID（avatar/frame/skin 表） |
| expire_at | `int64` | 到期时间（unix 秒）；0 = 永久 |

## login.v1（api/proto/login/v1/login.proto）

### 协议号（帧头 cmd）

| Cmd | 值 | 说明 |
| --- | --- | --- |
| CMD_UNSPECIFIED | 0 |  |
| CMD_LOGIN | 1 | 账号密码登录 |
| CMD_REGISTER | 2 | 账号密码注册（注册即登录） |

### 消息结构（body 内容）

**LoginReq**（Req）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| account | `string` | 账号 |
| pwd | `string` | 密码 |

**LoginResp**（Resp）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| code | `Code` | 业务码：0 成功；非 0 失败（客户端按码区分原因） |
| msg | `string` | 提示信息 |
| player_id | `int64` | 玩家 ID（code=SUCCESS 时有效） |
| token | `string` | JWT，后续消息帧头 token 字段携带（code=SUCCESS 时有效） |

