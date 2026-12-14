package gameserver

import (
	"context"
	"math"
	"testing"

	"rf4server/internal/proto"
	"rf4server/internal/store"
)

// reelRootStrengthForTest 读轮根 csStrength 字段（FLOAT/DOUBLE 或 U32 位型）。
func reelRootStrengthForTest(t *testing.T, fields []proto.Field, wireClass string) float64 {
	t.Helper()
	idx := fieldIdxByCS(wireClass, csStrength)
	if idx < 0 || idx >= len(fields) {
		t.Fatalf("轮根字段缺失 idx=%d", idx)
	}
	switch fieldOpAt(wireClass, idx) {
	case "FLOAT", "DOUBLE":
		return fields[idx].Float
	case "U32":
		if fields[idx].Num == nil {
			return 0
		}
		return float64(proto.F32FromBits(uint32(*fields[idx].Num)))
	default:
		t.Fatalf("轮根字段不是浮点位型: %s", fieldOpAt(wireClass, idx))
		return 0
	}
}

func mustCreateReel(t *testing.T, srv *Server, itemID string) *store.Item {
	t.Helper()
	reel, err := srv.CreateItem(context.Background(), 1000001, itemID, "backpack", 1)
	if err != nil {
		t.Fatalf("CreateItem %s: %v", itemID, err)
	}
	return reel
}

func reloadReel(t *testing.T, db *store.DB, guid string) *store.Item {
	t.Helper()
	row, err := db.GetItemByGUID(context.Background(), guid)
	if err != nil || row == nil {
		t.Fatalf("GetItemByGUID %s: %v", guid, err)
	}
	return row
}

// TestReelStrengthTableIsEmbedded 确保规格表随二进制编译，不依赖运行目录或发布包文件白名单。
func TestReelStrengthTableIsEmbedded(t *testing.T) {
	t.Parallel()
	if len(reelStrengthJSON) == 0 {
		t.Fatal("轮根规格表未嵌入二进制")
	}
	loadReelStrengthTable()
	if len(reelStrengthTable) < 500 {
		t.Fatalf("轮根规格表加载条目过少: %d", len(reelStrengthTable))
	}
}

// TestReelStrengthAnchors 锁定规格表锚点值（防转录手误/文件缺失）。
func TestReelStrengthAnchors(t *testing.T) {
	t.Parallel()
	for itemID, want := range map[string]float64{
		"spin_5274": 127.94, // Turion SW 30000，官方实抓轮根 126.35
		"spin_5677": 45.89,  // Tagara II 6000，官方实抓 44.77/44.42
		"spin_6043": 71.2,   // Venga II 6000
	} {
		got, ok := reelRootSpec(itemID)
		if !ok {
			t.Fatalf("规格表缺锚点 %s", itemID)
		}
		if math.Abs(got-want) > 0.01 {
			t.Fatalf("%s root_spec=%f 期望 %f", itemID, got, want)
		}
	}
}

// TestReelRootUsesStrengthSpec 规格表命中的轮子：轮根 = root_spec（主动齿轮满耐久），
// 不再是摩擦片值（旧口径 22.7）。
func TestReelRootUsesStrengthSpec(t *testing.T) {
	t.Parallel()
	srv, db := newRigTestServer(t)
	reel := mustCreateReel(t, srv, "spin_6043")
	row := reloadReel(t, db, reel.GUID)
	fields, err := FieldsFromJSON(row.FieldsJSON)
	if err != nil {
		t.Fatal(err)
	}
	root := reelRootStrengthForTest(t, fields, row.WireClass)
	if math.Abs(root-71.2) > 0.02 {
		t.Fatalf("轮根=%f，期望规格 71.2（旧口径摩擦片值 22.7）", root)
	}
}

// TestReelRootScalesWithGearDurability 主动齿轮耐久下降时轮根按磨损率的 70% 衰减。
func TestReelRootScalesWithGearDurability(t *testing.T) {
	t.Parallel()
	srv, db := newRigTestServer(t)
	reel := mustCreateReel(t, srv, "spin_6043")
	fields, err := FieldsFromJSON(reel.FieldsJSON)
	if err != nil {
		t.Fatal(err)
	}
	gear, _, _, ok := srv.selectedReelPart(context.Background(), fields, reelPartCatGear)
	if !ok || gear == nil {
		t.Fatal("轮子缺少主动齿轮子件")
	}
	if !setReelChildDurability(gear, 0.5) {
		t.Fatal("写主动齿轮耐久失败")
	}
	// 落库后再走 canon，保证主动齿轮强度读取的是持久化状态。
	fj, err := FieldsToJSON(fields)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateItemFields(context.Background(), reel.GUID, fj, reel.Qty, reel.Durability, reel.Workmanship, reel.RigGUID); err != nil {
		t.Fatal(err)
	}
	row := reloadReel(t, db, reel.GUID)
	fields, err = FieldsFromJSON(row.FieldsJSON)
	if err != nil {
		t.Fatal(err)
	}
	if !srv.canonicalizeReelStrength(context.Background(), row, fields) {
		t.Fatal("canonicalizeReelStrength 未生效")
	}
	root := reelRootStrengthForTest(t, fields, row.WireClass)
	if math.Abs(root-71.2*0.65) > 0.02 {
		t.Fatalf("主动齿轮 0.5 时轮根=%f，期望 %f", root, 71.2*0.65)
	}
}

// TestReelRootNotCollapsedByWornWasher 摩擦片磨穿（拖力=0）不得把轮根一起写塌：
// 旧口径轮根=摩擦片当前值，磨穿即 0，客户端负载条分母归零直接爆红。
func TestReelRootNotCollapsedByWornWasher(t *testing.T) {
	t.Parallel()
	srv, db := newRigTestServer(t)
	reel := mustCreateReel(t, srv, "spin_6043")
	fields, err := FieldsFromJSON(reel.FieldsJSON)
	if err != nil {
		t.Fatal(err)
	}
	wornOut, found := srv.degradeFrictionWasherFields(context.Background(), reel, fields, 1)
	if !found || !wornOut {
		t.Fatalf("磨穿摩擦片: wornOut=%v found=%v", wornOut, found)
	}
	row := reloadReel(t, db, reel.GUID)
	srv.canonicalizeReelStrength(context.Background(), row, fields)
	root := reelRootStrengthForTest(t, fields, row.WireClass)
	if math.Abs(root-71.2) > 0.02 {
		t.Fatalf("摩擦片磨穿后轮根=%f，期望保持规格 71.2", root)
	}
}

// 未收录轮型按定义额定泄力计算，摩擦片磨穿不影响轮根。
func TestReelRootFallbackForUnlistedReel(t *testing.T) {
	t.Parallel()
	srv, db := newRigTestServer(t)
	reel := mustCreateReel(t, srv, "old_spinreel")
	row := reloadReel(t, db, reel.GUID)
	fields, err := FieldsFromJSON(row.FieldsJSON)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reelRootSpec(row.ItemID); ok {
		t.Skipf("%s 已进入规格表，回退用例失效", row.ItemID)
	}
	ctx := t.Context()
	def, err := srv.itemDefForRow(ctx, row)
	if err != nil || def == nil {
		t.Fatalf("读轮定义失败: %v", err)
	}
	want := reelDragMaxKg(def) * row.Workmanship
	if worn, found := srv.degradeFrictionWasherFields(ctx, row, fields, 1); !worn || !found {
		t.Fatal("未能磨穿摩擦片")
	}
	row.Durability = 0.1
	if gear, _, _, found := srv.selectedReelPart(ctx, fields, reelPartCatGear); found {
		setReelChildDurability(gear, 0.5)
		want *= 0.65
	}
	row.FieldsJSON, err = FieldsToJSON(fields)
	if err != nil {
		t.Fatal(err)
	}
	srv.canonicalizeReelStrength(ctx, row, fields)
	root := reelRootStrengthForTest(t, fields, row.WireClass)
	if math.Abs(root-want) > 0.02 {
		t.Fatalf("未收录轮根=%f，期望 %f", root, want)
	}
}

// TestReelLockedDragMatchesRootSpec 统一后的锁轮承力口径：规格表收录的轮子
// 锁轮承力 = 规格按主动齿轮磨损折算，与客户端轮根字段同源（机构强度设计，见
// reel_mech_strength_test.go）；摩擦片基准制动力（1~29 档泄力）不变。
func TestReelLockedDragMatchesRootSpec(t *testing.T) {
	t.Parallel()
	srv, db := newRigTestServer(t)
	reel := mustCreateReel(t, srv, "spin_6043")
	row := reloadReel(t, db, reel.GUID)
	perf, err := srv.syncReelPerformance(context.Background(), row)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(perf.BaseDragKg-22.7) > 0.05 {
		t.Fatalf("基础制动力=%f，期望摩擦片额定 22.7", perf.BaseDragKg)
	}
	if math.Abs(perf.LockedDragKg-71.2) > 0.02 {
		t.Fatalf("锁轮承力=%f，期望机构强度 71.2（旧口径 22.7×1.4=31.8 已废弃）", perf.LockedDragKg)
	}
}

func TestReelMechanismMissingLifeAndBrokenGear(t *testing.T) {
	srv, _ := newRigTestServer(t)
	reel := mustCreateReel(t, srv, "spin_6043")
	fields := snapshotFields(t, reel.FieldsJSON)
	gear := reelMechanism(fields)
	if gear == nil {
		t.Fatal("缺少主动齿轮")
	}
	reel.Durability = 0.2
	idx := fieldIdxByCS(gear.Class, csDurability)
	gear.Fields[idx].Num = nil
	srv.canonicalizeItemPhysicalFields(t.Context(), reel, fields)
	if got := reelChildDurability(gear); got != 1 {
		t.Fatalf("缺失齿轮耐久不应继承综合磨损，得到 %g", got)
	}
	for _, tc := range []struct{ life, want float64 }{
		{1, 100}, {0.9, 93}, {0.5, 65}, {0.01, 30.7}, {0, 0},
	} {
		setReelChildDurability(gear, tc.life)
		srv.canonicalizeItemPhysicalFields(t.Context(), reel, fields)
		if got := reelMechanismStrength(100, fields); math.Abs(got-tc.want) > 1e-5 {
			t.Fatalf("主动齿轮耐久 %v 时强度=%v，期望 %v", tc.life, got, tc.want)
		}
	}
}
