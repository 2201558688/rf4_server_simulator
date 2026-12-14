# 用主动齿轮判定渔轮过载

Status: done

## Problem Statement

#746 从轴承读取炸轮门槛和补判耐久，过载损伤却写入主动齿轮。只换轴承就能恢复门槛，换齿轮反而无效。

## Solution

按当前安装的主动齿轮计算机械强度，客户端轮根、锁轮最弱环和普通收录轮的机械承力共用结果。补判容忍时间读取该齿轮的原始剩余耐久。

## User Stories

玩家能通过更换磨损的主动齿轮恢复承力。只更换轴承时，普通泄力与抛投手感可变，炸轮门槛保持不变。

## Implementation Decisions

- [事实] 过载写入 gear_damage.go 的 damageReelLockOverload，槽位由 reelMechanism 定位。reelPartWearFor 记录完整寿命比例。旧的同步磨损样本无法区分轴承与齿轮各自的因果作用。
- [推断] [GameKee 负载说明](https://www.gamekee.com/rf4/599350.html)按最弱件判定。[FARM TROF 磨损计算器](https://rr4farmtrof.com/zh-Hans/knowledge-base/wear-calculator/)与[社区轮表](https://steamcommunity.com/sharedfiles/filedetails?id=2994258513)给出的在用机构强度为额定值 × (1 − 0.7 × 主动齿轮磨损率)。这属于社区模型，尚无官服独立换件实测。明确损坏的齿轮耐久为零，不能靠保留强度继续使用。缺失耐久按满值。
- 电轮电机只限制锁轮输出。未收录型号的炸轮基准沿用定义泄力乘工艺。过载时在原事务中把轮根强度与主动齿轮一并清零。协议结构与表结构不变。
- 与 specs/capabilities/gear-and-line-load.md 第 8 节的轴承约定冲突，提请维护者评审。原约束文件保持不变。

## Testing Decisions

分别改变齿轮和轴承，核对最弱环、轮根、补判时间、普通锁轮承力及工坊换件。覆盖电轮、未收录型号、缺失和显式零耐久。

- 修复前，轴承耐久 70%、主动齿轮耐久 10% 的补判错误读到 70%。修复后读取 10%，强度为额定值的 37%。
- TestResolveGearBreakUsesHandleAndDriveGear 把鱼竿强度设为轮子额定值的 80%。仅轴承磨损时最弱环仍为竿，主动齿轮磨损一半时切换为轮。
- TestWorkshopBrokenMechanism 覆盖新旧坏轮的背包投影、工坊报价与维修后额定强度恢复。
- 本地通过 Go overlay 另测静态库全部 720 款渔轮，576 款使用规格表，144 款回退估算。每款设轴承耐久 15%、齿轮耐久 50%，断件强度和轮根均为初始值的 65%。没有缺失齿轮或无效强度。

- 本地全仓 go test ./... 通过，gameserver 371.307s。go vet ./...、go build ./... 与 doccheck 通过。未实机验证。

## Out of Scope

断竿、正常泄力、其他零件耗尽导致的停用、断件上报优先级、工坊价格与磨损速率。
