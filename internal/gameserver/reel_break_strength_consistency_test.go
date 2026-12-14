package gameserver

import (
	"math"
	"testing"
)

// TestReelBreakStrengthMatchesLockedDragOnListedReels 钉住"同一只轮子不能有两个
// 承力数字"：规格表收录的轮型上，17/9 炸轮门槛与锁轮承力必须相等（都是
// root_spec × 轴承耐久）。两者分叉会让轴承磨到一半时，断件候选按一半判、
// 派鱼上限却仍按满值放行。
func TestReelBreakStrengthMatchesLockedDragOnListedReels(t *testing.T) {
	srv, db := newRigTestServer(t)
	ctx := t.Context()
	for _, itemID := range []string{"spin_6043", "spin_5274"} {
		reel, err := srv.CreateItem(ctx, reviewWearUID, itemID, "backpack", 1)
		if err != nil {
			t.Fatalf("%s: %v", itemID, err)
		}
		fields, err := FieldsFromJSON(reel.FieldsJSON)
		if err != nil {
			t.Fatal(err)
		}
		bearing, _, _, ok := srv.selectedReelPart(ctx, fields, reelPartCatBearing)
		if !ok || !setReelChildDurability(bearing, 0.5) {
			t.Fatalf("%s: 设置轴承耐久失败", itemID)
		}
		fj, err := FieldsToJSON(fields)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.UpdateItemFields(ctx, reel.GUID, fj, reel.Qty, reel.Durability, reel.Workmanship, reel.RigGUID); err != nil {
			t.Fatal(err)
		}
		row := reloadReel(t, db, reel.GUID)
		rowFields, err := FieldsFromJSON(row.FieldsJSON)
		if err != nil {
			t.Fatal(err)
		}
		brk, ok := srv.reelBreakStrength(ctx, row, rowFields)
		if !ok {
			t.Fatalf("%s: 炸轮门槛不可用", itemID)
		}
		locked := srv.reelLockedDragFromRow(ctx, row)
		if math.Abs(brk-locked) > 1e-6 {
			t.Fatalf("%s: 炸轮门槛 %v 与锁轮承力 %v 分叉", itemID, brk, locked)
		}
	}
}

// TestReelBreakStrengthSurvivesWornWasherOnUnlistedReel 钉住刻意保留的差异：
// 规格表未收录的轮型上，摩擦片磨穿后锁轮承力归零（泄力失效），但炸轮门槛
// 只按轴承耐久折算，不能一起归零——否则磨穿摩擦片就让轮子永远炸不掉。
func TestReelBreakStrengthSurvivesWornWasherOnUnlistedReel(t *testing.T) {
	srv, db := newRigTestServer(t)
	ctx := t.Context()
	reel, err := srv.CreateItem(ctx, reviewWearUID, "old_spinreel", "backpack", 1)
	if err != nil {
		t.Fatal(err)
	}
	row := reloadReel(t, db, reel.GUID)
	if _, listed := reelRootSpec(row.ItemID); listed {
		t.Skipf("%s 已进入规格表，回退用例失效", row.ItemID)
	}
	fields, err := FieldsFromJSON(row.FieldsJSON)
	if err != nil {
		t.Fatal(err)
	}
	if worn, found := srv.degradeFrictionWasherFields(ctx, row, fields, 1); !worn || !found {
		t.Fatal("未能磨穿摩擦片")
	}
	if bearing, _, _, ok := srv.selectedReelPart(ctx, fields, reelPartCatBearing); ok {
		setReelChildDurability(bearing, 0.5)
	}
	row.FieldsJSON, err = FieldsToJSON(fields)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateItemFields(ctx, row.GUID, row.FieldsJSON, row.Qty, row.Durability, row.Workmanship, row.RigGUID); err != nil {
		t.Fatal(err)
	}
	row = reloadReel(t, db, row.GUID)
	rowFields, err := FieldsFromJSON(row.FieldsJSON)
	if err != nil {
		t.Fatal(err)
	}
	if got := srv.reelLockedDragFromRow(ctx, row); got > 1e-9 {
		t.Fatalf("摩擦片磨穿后锁轮承力应归零，实得 %v", got)
	}
	brk, ok := srv.reelBreakStrength(ctx, row, rowFields)
	if !ok || brk <= 0 {
		t.Fatalf("炸轮门槛不应随摩擦片磨穿归零: kg=%v ok=%v", brk, ok)
	}
}
