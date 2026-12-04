package gameserver

import (
	"context"
	"math"
	"testing"
	"time"

	"rf4server/internal/ecology/paint"
	"rf4server/internal/store"
)

func TestBaitFirstRollDefaultsOff(t *testing.T) {
	if (&Server{}).baitFirstEnabled() {
		t.Fatal("bait-first roll must be disabled without an explicit tunable")
	}
}

func TestBaitFirstChanceUsesWeatherAndHappyHour(t *testing.T) {
	if got := baitFirstChance(.2, 0); got != .2 {
		t.Fatalf("base chance=%v, want .2", got)
	}
	if got := baitFirstChance(.2, .1); math.Abs(got-.22) > 1e-9 {
		t.Fatalf("happy-hour chance=%v, want .22", got)
	}
}

func TestBaitFirstCandidateTableAppliesFishZones(t *testing.T) {
	s, db := seedBaitRuleTest(t)
	saveZoneForTest(t, db, store.FishZone{
		Loc: "rules-test", Name: "拟鲤专区", Kind: "grid_rect",
		GX0: 2, GZ0: 2, GX1: 4, GZ1: 4, Mode: "exclusive", Enabled: true,
		Fish: []store.FishZoneFish{{FishKey: "c.roach", Weight: 1, Enabled: true}},
	})
	reloadZonesForTest(t, s)
	ctx := context.Background()
	c := fishRollContext{
		loc: "level_900_rules", baits: []string{"rule_worm"}, now: time.Now(),
		x: 100, z: 100, hasPos: true, cache: newFishingRollCache(),
	}
	statLoc := s.cachedResolveStatLoc(ctx, c, c.loc)
	cands, _, _, _, ok := s.baitFirstCandidateTable(ctx, c, statLoc, neutralFishingSkillBonus())
	if !ok || len(cands) == 0 {
		t.Fatalf("candidate table unavailable: ok=%v cands=%d", ok, len(cands))
	}
	for _, cand := range cands {
		if cand.FishKey != "c.roach" {
			t.Fatalf("exclusive zone leaked %q into bait-first candidates", cand.FishKey)
		}
	}
}

func TestBaitFirstCandidateTableAppliesBiteGates(t *testing.T) {
	s, db := seedBaitRuleTest(t)
	if _, err := db.SQL.Exec(`INSERT OR REPLACE INTO fish_ecology(fish_key,diet_json,enabled) VALUES
		('c.roach','{"worm":0.9,"lure":0.5}',1),
		('frog','{"worm":0.1,"lure":0.2}',1)`); err != nil {
		t.Fatal(err)
	}
	setBiteGateSwitch(t, s, "1")
	setBaitRuleTunable(t, s, "bite_gate_diet_floor", "0")
	ctx := context.Background()
	c := fishRollContext{
		loc: "level_900_rules", baits: []string{"rule_worm"}, now: time.Now(),
		x: 100, z: 100, hasPos: true, rigType: 12, cache: newFishingRollCache(),
	}
	statLoc := s.cachedResolveStatLoc(ctx, c, c.loc)
	cands, _, _, _, ok := s.baitFirstCandidateTable(ctx, c, statLoc, neutralFishingSkillBonus())
	if !ok {
		t.Fatal("candidate table unavailable")
	}
	foundRoach := false
	for _, cand := range cands {
		if cand.FishKey == "c.roach" {
			foundRoach = true
		}
		if cand.FishKey == "frog" {
			t.Fatal("bite gate let lure-nonpredator frog into bait-first candidates")
		}
	}
	if !foundRoach {
		t.Fatal("bite gate removed a valid worm-eating candidate")
	}
}

func TestFishActiveBoostUsesPaintWeightFallback(t *testing.T) {
	s, db := seedBaitRuleTest(t)
	p := store.FishPaint{
		Loc: "rules-test", FishKey: "c.roach", Mode: "global",
		Weight: 4, Color: "#fff", DeepMinM: 8, Enabled: true,
	}
	if err := db.SaveFishPaint(context.Background(), &p, "test"); err != nil {
		t.Fatal(err)
	}
	s.invalidateFishActiveBoosts()
	boost, rarity, ok := s.fishActiveBoostFor(context.Background(), "rules-test", "c.roach")
	if !ok || boost != 3 || rarity != 1 {
		t.Fatalf("paint fallback boost=%v rarity=%d ok=%v, want 3/1/true", boost, rarity, ok)
	}
	if boost, _, ok := s.fishActiveBoostFor(context.Background(), "rules-test", "frog"); ok {
		t.Fatalf("unexpected fallback boost for unconfigured fish: %v", boost)
	}
}

func TestFishActiveBoostCacheRefreshesSeededTier(t *testing.T) {
	s, db := seedBaitRuleTest(t)
	p := store.FishPaint{
		Loc: "克马羚诺也湖", FishKey: "midori_g", Mode: "global",
		Weight: 50, Color: "#fff", DeepMinM: 8, Enabled: true,
	}
	if err := db.SaveFishPaint(context.Background(), &p, "test"); err != nil {
		t.Fatal(err)
	}
	s.invalidateFishActiveBoosts()
	boost, rarity, ok := s.fishActiveBoostFor(context.Background(), p.Loc, p.FishKey)
	if !ok || boost != 12 || rarity != 4 {
		t.Fatalf("cached default tier boost=%v rarity=%d ok=%v, want 12/4/true", boost, rarity, ok)
	}
}

func TestDeepHotspotOnlyCountsHabitatWater(t *testing.T) {
	s, db := seedBaitRuleTest(t)
	ctx := context.Background()
	cells := []store.WaterCell{{GX: 0, GZ: 0, Kind: "river", Depth: 5}, {GX: 1, GZ: 0, Kind: "river", Depth: 20}}
	for i := 2; i < 101; i++ {
		cells = append(cells, store.WaterCell{GX: i, GZ: 0, Kind: "river", Depth: 5})
	}
	if err := db.ReplaceFishWaterCells(ctx, "rules-test", cells); err != nil {
		t.Fatal(err)
	}
	p := store.FishPaint{Loc: "rules-test", FishKey: "c.roach", Mode: "deep", Weight: 10, DeepMinM: 15}
	hot := map[int64]struct{}{paint.CellKey(1, 0): {}}
	act := s.hotspotActivityOf(ctx, "rules-test", p, hot)
	if act.total != 10 || act.hot != 10 {
		t.Fatalf("deep hotspot activity total=%v hot=%v, want only habitat water 10/10", act.total, act.hot)
	}
}

func TestBaitFirstEvidenceRetriesAfterLoadFailure(t *testing.T) {
	s, db := seedBaitRuleTest(t)
	ctx := context.Background()
	if _, err := db.SQL.Exec(`ALTER TABLE companion_bait_fish RENAME TO companion_bait_fish_unavailable`); err != nil {
		t.Fatal(err)
	}
	s.loadBaitFirstEvidence(ctx)
	if s.baitFirstLoaded {
		t.Fatal("failed evidence load must remain retryable")
	}
	if _, err := db.SQL.Exec(`ALTER TABLE companion_bait_fish_unavailable RENAME TO companion_bait_fish`); err != nil {
		t.Fatal(err)
	}
	s.loadBaitFirstEvidence(ctx)
	if !s.baitFirstLoaded {
		t.Fatal("successful retry must mark evidence loaded")
	}
}

// 底层分母函数只按传入基准叠昼夜。
func TestBaitFirstDenominatorBaseIgnoresPointModifiers(t *testing.T) {
	s, _ := seedBaitRuleTest(t)
	ctx := context.Background()
	// 生态关闭时分母等于传入基准和。
	keys := []string{"c.roach", "frog"}
	wts := []float64{30, 10}
	got := s.baitFirstDenominatorBase(ctx, fishRollContext{now: time.Now()}, "rules-test", keys, wts)
	if math.Abs(got-40) > 1e-9 {
		t.Fatalf("denom base=%v, want 40 (传入基准和)", got)
	}
	// 传入大基准时按原样求和。
	if got2 := s.baitFirstDenominatorBase(ctx, fishRollContext{now: time.Now()}, "rules-test", []string{"c.roach", "frog"}, []float64{300, 1}); math.Abs(got2-301) > 1e-9 {
		t.Fatalf("denom base=%v, want 301 (原样基准和)", got2)
	}
	// 无效/禁用权重不计入分母。
	if got3 := s.baitFirstDenominatorBase(ctx, fishRollContext{now: time.Now()}, "rules-test", []string{"c.roach", "frog"}, []float64{0, -5}); got3 != 0 {
		t.Fatalf("invalid weights must not enter denom, got=%v", got3)
	}
}

// 候选表分母取本格在场鱼：global 权重计入，area 本格没涂的不计入。
func TestBaitFirstCandidateTableDenomUsesPointFish(t *testing.T) {
	s, db := seedBaitRuleTest(t)
	ctx := context.Background()
	if _, err := db.SQL.Exec(`INSERT OR REPLACE INTO fish_weight_override(loc,fish_key,weight,enabled,updated_by,updated_ts)
		VALUES('rules-test','c.roach',30,1,'test',0),('rules-test','frog',10,1,'test',0)`); err != nil {
		t.Fatal(err)
	}
	// c.roach global=300 本格在场；frog area 只涂 (99,99)。
	roach := store.FishPaint{Loc: "rules-test", FishKey: "c.roach", Mode: "global", Weight: 300, Color: "#fff", Enabled: true}
	if err := db.SaveFishPaint(ctx, &roach, "test"); err != nil {
		t.Fatal(err)
	}
	frog := store.FishPaint{Loc: "rules-test", FishKey: "frog", Mode: "area", Weight: 10,
		Cells: [][3]int{{99, 99, 10}}, Color: "#fff", Enabled: true}
	if err := db.SaveFishPaint(ctx, &frog, "test"); err != nil {
		t.Fatal(err)
	}
	c := fishRollContext{
		loc: "level_900_rules", baits: []string{"rule_worm"}, now: time.Now(),
		x: 12*paint.CellM + 4, z: 12*paint.CellM + 4, hasPos: true, cache: newFishingRollCache(),
	}
	statLoc := s.cachedResolveStatLoc(ctx, c, c.loc)
	_, _, _, denom, ok := s.baitFirstCandidateTable(ctx, c, statLoc, neutralFishingSkillBonus())
	if !ok {
		t.Fatal("candidate table unavailable")
	}
	// 分母应为 300。
	if math.Abs(denom-300) > 1e-9 {
		t.Fatalf("denom=%v, want 300 (本格在场鱼基准和)，不应含本格不出的 frog 10", denom)
	}
}
