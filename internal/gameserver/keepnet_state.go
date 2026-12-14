package gameserver

// 25.f24（bapnijnooje）物品状态位。鱼市卖鱼列表与鱼护格这类物品卡按「稀有」
// 位渲染紫色稀有标；结算卡与图鉴的紫/粉分级另走 25.f4（jmpghlofkoc）。
//
// 不能用 bit0：bapnijnooje 的 bit0 是 VintageItem（复古，老式装备），
// 对鱼置位只会让物品卡显示「复古」文案。鱼种稀有度对应的是枚举里的
// RareItem / BigRareItem 两位：
//   - RareItem（bit3）   = 稀有物品，鱼市/鱼护卡片画紫标；
//   - BigRareItem（bit4） = 极其稀有物品，画粉标。
//
// 依据：客户端本地化按 VintageItem、LimitedEdition、RareItem、BigRareItem、
// CollectionPart、HandMade 排列；静态物品表里唯一带 bit3 的
// pilkr_10208_fu88_sbtn 正是「Saltmaster - SBH 88」特别版鱼竿，bit0 则出现在
// old_spinreel（老式渔轮）上。两条都与「复古 / 稀有」的语义对得上。
const (
	keepnetStateVintage  uint32 = 1 << 0  // 1=复古/稀有（装备语义，鱼不使用）
	keepnetStateRare     uint32 = 1 << 3  // 1=稀有物品（RareItem）
	keepnetStateBigRare  uint32 = 1 << 4  // 1=极其稀有物品（BigRareItem）
	keepnetStateNameable uint32 = 1 << 22 // 蓝冠未命名可命名位
)

// keepnetStateBits 汇总 25.f24 状态位：稀有鱼种置 RareItem/BigRareItem，
// 蓝冠未命名保留可命名位。鱼不使用 Vintage 位；旧快照里的 bit0 由
// keepnetItemTree 负责清掉。
func keepnetStateBits(grade int, nameZh string, rarity int64) uint32 {
	var state uint32
	switch rarity {
	case 1:
		state |= keepnetStateRare
	case 2:
		state |= keepnetStateBigRare
	}
	if grade >= 4 && nameZh == "" {
		state |= keepnetStateNameable
	}
	return state
}
