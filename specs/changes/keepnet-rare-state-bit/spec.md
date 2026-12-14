# 鱼市稀有鱼卡补紫色稀有位（25.f24）

Status: cancelled

## Problem Statement

在鱼市卖鱼列表里，稀有鱼种（如食用蟹 `ed_crab`，静态表 rarity=1）的卡片只显示达标绿旗，不显示紫色稀有标；玩家的稀有鱼看起来和普通鱼一样。结算卡与图鉴的紫/粉标正常，说明鱼种稀有度（25.f4）本身有值。

实机确认（2026-12-06）：同一尾稀有鱼在**鱼护**卡片上能看到紫标，在**鱼市**卡片上没有。因此 f4 链路是通的，问题落在鱼市卡片自己的 UI。

## Solution

服务端 25.f4 已经正确下发稀有度，鱼护/详情/图鉴都能按它渲染。鱼市卡片使用的是客户端 `RUIMarketOrganismCell` 的 `table_cell_organism` 预制体，**没有 rare/srare 子节点**；同版本客户端的鱼护卡片 `RUIOrganismCell` 才有。服务端无法凭空让一个不存在的客户端 UI 节点显示出来，鱼市紫标只能通过客户端补 UI 解决。

在排查过程中同时修正了 25.f24 的状态位语义：`bapnijnooje` 的 bit0 是 VintageItem（复古），不是鱼稀有度；稀有/超稀有应分别用 RareItem（bit3）/ BigRareItem（bit4）。这只是把物品状态位写对，不改变鱼市卡片的渲染。

## User Stories

1. 作为玩家，我希望在鱼市卖鱼列表和鱼护里一眼看出稀有鱼种，以便挑着卖、留标本。
2. 边界：普通鱼种的卡片不得出现稀有标；导入快照里的旧状态位不能把普通鱼标成稀有。
3. 边界：蓝冠未命名鱼的可命名位（1<<22）与稀有位同时存在时互不覆盖。
4. 边界：结算卡与图鉴的紫/粉分级不受影响（仍按 f4 0/1/2）。
5. **未达成（客户端限制）**：鱼市卡片没有 rare/srare 节点，服务端无法补出紫标。

## Implementation Decisions

- `internal/gameserver/keepnet_state.go`：25.f24 状态位改用 RareItem（bit3）/ BigRareItem（bit4），不再使用 Vintage（bit0），与蓝冠可命名位合并输出。
- `internal/gameserver/handlers_game.go`：`buildKeepnet25` 改用 `keepnetStateBits`；所有走它的路径（结算、护网、快照、交易卡、标本板）自动带上新状态位。
- `internal/gameserver/native_inventory.go`：导入快照路径按静态表 `species_rarity` 覆盖 25.f24 的稀有位，并清掉旧快照里误写的 Vintage（bit0），无关功能位（如 0x4）保持不变。
- **客户端事实**：4.0.25034 的鱼市卡片 `RUIMarketOrganismCell` / `table_cell_organism` 只有 `trophy/strophy/valuable/spoil`；鱼护卡片 `RUIOrganismCell` 另有 `rare/srare`。鱼市紫标不在服务端可达范围内。
- 数据与迁移：不改表结构、不加迁移；静态表 `species_rarity` 已有 252 条，沿用。
- 兼容：客户端基线 4.0.25034；旧档在下一次 4/1 / 4/5 / 4/22 重建时自然获得新位，无需人工修档。回滚只需还原两处状态位计算。

## Testing Decisions

- 单元（`internal/gameserver/keepnet_rarity_test.go`）：`buildKeepnet25` 稀有鱼 f24 bit3=1、超稀有 f24 bit4=1；普通鱼 bit0/bit3/bit4=0；蓝冠未命名同时有 bit22；f4 仍按 0/1/2 输出。
- 存储（真实 SQLite 快照路径）：导入快照的旧 f24 被静态表覆盖——稀有鱼补位、删除 `species_rarity` 行后普通鱼清位，且无关功能位 0x4 保留。
- 期望值来源：客户端本地化 `kItemState_VintageItem / LimitedEdition / RareItem / BigRareItem / CollectionPart / HandMade` 的顺序，以及静态物品表的状态位分布——唯一带 bit3 的 `pilkr_10208_fu88_sbtn` 是「Saltmaster - SBH 88」特别版鱼竿，bit0 出现在 `old_spinreel`（老式渔轮）上；不是用同一段代码复算。
- **实机**（2026-12-06）：同一尾稀有鱼在鱼护卡片有紫标；鱼市卡片没有，确认是客户端鱼市卡片 UI 缺节点，不是服务端字段问题。
- 回滚后 `TestKeepnet25RarityField` / `TestKeepnetItemTreeRarityOverride` 新增断言变红。

## Out of Scope

- 不改 25.f4 的语义与紫/粉分级；不改结算卡、图鉴、标本板各自的 f4 渲染。
- 不改鱼市价格、询价 302 响应形状。
- **不改客户端资源或图标**；鱼市卡片补 rare/srare 节点属于客户端改动，服务端仓库无法完成。

## Further Notes

- `[事实]` 静态库与玩家运行库 `species_rarity` 均含 `ed_crab=1`；`keepnetItemTree` / `buildKeepnet25` 已下发 f4=1，结算卡与图鉴按 f4 渲染。
- `[事实]` `bapnijnooje` 的 bit0 是 VintageItem（复古，老式装备）；客户端本地化把 RareItem/BigRareItem 排在其后，静态物品表里 bit3 只出现在特别版鱼竿 `pilkr_10208_fu88_sbtn`（Saltmaster - SBH 88）上，bit0 出现在 `old_spinreel` 上。上一版把稀有位写成 bit0 是错的。
- `[事实]` 4.0.25034 客户端鱼市卡片 `RUIMarketOrganismCell`（`resources.assets` 的 `table_cell_organism`）子节点为 bckgnd / preview / container(name,weight,timestamp,cost,monets) / trophy / strophy / valuable / spoil；鱼护卡片 `RUIOrganismCell` 另有 rare / srare。鱼市卡片没有稀有标节点，服务端字段无法补出。
- `[事实]` 实机结果：鱼护有紫标、鱼市没有；说明 f4/f24 已到达客户端，缺的是鱼市卡片 UI。
- 现象来源：玩家截图（罕见鱼种卡片右上只有绿色达标旗，没有紫色稀有标；同一尾鱼的详情页有紫色「罕见的鱼种」标签）。
