# 生态编辑器（PR-4 定稿口径）

管理后台的生态编辑器负责维护每张水域的鱼群画笔、热点几何和水域标记。判鱼链与后台诊断共用同一套口径，避免「后台显示在场、实际不出鱼」。

## 数据模型

`fish_paint` 一鱼一行，PR-4 起只保留下列列：

| 列 | 含义 |
|---|---|
| `mode` | `global` 全域 / `area` 深度带区域 |
| `weight` / `color` / `enabled` | 基础权重（1–199）、展示色、启用态 |
| `group_name` / `zone_enabled` | 同科组名、该鱼热点总开关 |
| `zone_depth_bands_json` | 活动区：`[[min,max],...]`，米制浮点、厘米精度 |
| `zone_fixed_points_json` / `zone_shared_points_json` | 自身热点几何与同科临时热点 |
| `zone_pref_depth` | 最爱水深（米，0=未设） |
| `updated_ts` / `updated_by` | 审计 |

旧涂色模型（`cells_json`、`zone_cells_json`、`zone_mode`、`zone_points_json`、`deep_min_m`）
与派生表 `fish_active_zone` 已删除；活动区只由深度带表达，热区只由固定点几何表达。

## 单位与深度来源

- 深度带、偏爱水深、哈希 `DepthM`、水域格 `WaterCell.Depth` 都是**米制 `float64`，精度到厘米**。
- 客户端钓深 `c.depthCM` / `LureDepthCM` 是 `int64` 厘米，只在边界 `÷100` 转米。
- 水层判据只认 `c.depthCM/100` 与图一毫米真源 `localCastWaterDepthM`；`spotEnv.DepthM`
  是坐标哈希的模拟值，**不作判据**。真源 miss 时不得把它清零。
- `fish_water_mask.depth` 由 `INTEGER` 重建为 `REAL`（迁移 00114），旧值不乘除。
  深度带也是原有米值，不做数值迁移。没有 00115，也没有 ×100 方案。

## 判鱼入口

`paint.WeightAt(p, depthKnown, depthM)` 是唯一入口，判鱼链与三只读诊断接口共用：

- `enabled=false` 返回 `-1`，调用方保持原权重；
- `global` 直接返回基础权重；
- `area` 空深度带返回 `0`，带内返回权重，带外返回 `0`；水深未知时放行，避免遮罩缺失把整图鱼干空。

热区一律由 `EffectiveHotspots()` + `HotspotHit()` 判定（路亚方块、其余圆形），
面积由 `FishActivityArea` / `ActiveHotspotArea` 计算，与后台诊断同分母。
热点零和折算使用 `ClusterRedistributeWithFloor`，并保证非热点格折算权重不低于 1。

## 倍率

生效倍率真源是 `fish_active_boost.boost`；缺省按档位基础值（6 / 8 / 15）
除以昼夜四项之和，两位小数。逐鱼 `boost_base`、稀有度覆盖与 tunable
`fish_hotspot_boost_base` 参与写入口径。旧 `fish_active_zone_boost` 兜底已删除。

## 写入口护栏

`SavePaint`、`SetFixedPoints`、`SetZoneEnabled`、`SaveWater`、`SetGroup` 等改变热点几何、
活动区或 waters 的入口共用预算与封顶护栏：

- 预算：`ActiveHotspotArea × boost > FishActivityArea` 时自动休眠热点；
- 封顶：`hotspotFloorMaxBoost` 按「活动区格 − 固定点几何覆盖格」重算，保证冷格不低于 1；
- 热点来自实测数据、水深是模拟值：落水检查只告警，不硬拦写入。

水域视图只读展示（蓝色渐变表示刻度，非真实水深），只保留导出/导入 JSON；
导入仍走 `SaveWater`，会触发预算重算与水外固定点裁剪。

## 迁移

- `00114_water_depth_real.sql`：`fish_water_mask.depth` 改 `REAL`。
- `00116_drop_old_paint_model.sql`：删旧列、删 `fish_active_zone` 表、清旧 tunable 行；
  保留 `fish_active_zone_enabled` 总开关。
