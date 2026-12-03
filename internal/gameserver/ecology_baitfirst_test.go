package gameserver

import (
	"context"
	"testing"
	"time"

	"rf4server/internal/store"
)

func TestBaitFirstRollDefaultsOff(t *testing.T) {
	if (&Server{}).baitFirstEnabled() {
		t.Fatal("bait-first roll must be disabled without an explicit tunable")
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
	s, _ := seedBaitRuleTest(t)
	setBiteGateSwitch(t, s, "1")
	ctx := context.Background()
	c := fishRollContext{
		loc: "level_900_rules", baits: []string{"rule_lure"}, now: time.Now(),
		x: 100, z: 100, hasPos: true, rigType: 5, lureLayer: .3, cache: newFishingRollCache(),
	}
	statLoc := s.cachedResolveStatLoc(ctx, c, c.loc)
	cands, _, _, _, ok := s.baitFirstCandidateTable(ctx, c, statLoc, neutralFishingSkillBonus())
	if !ok {
		t.Fatal("candidate table unavailable")
	}
	for _, cand := range cands {
		if cand.FishKey == "frog" {
			t.Fatal("bite gate let lure-nonpredator frog into bait-first candidates")
		}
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
