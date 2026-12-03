package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestReplaceFishPaintLocRollsBackOnFailure(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "paint-replace.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	old := FishPaint{Loc: "lake", FishKey: "old", Mode: "global", Weight: 10, Color: "#fff", DeepMinM: 8, Enabled: true}
	if err := db.SaveFishPaint(ctx, &old, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SQL.Exec(`
		CREATE TRIGGER reject_fish_paint_import
		BEFORE INSERT ON fish_paint
		WHEN NEW.fish_key='bad'
		BEGIN SELECT RAISE(ABORT,'bad row'); END`); err != nil {
		t.Fatal(err)
	}
	rows := []FishPaint{
		{Loc: "lake", FishKey: "new", Mode: "global", Weight: 20, Color: "#fff", DeepMinM: 8, Enabled: true},
		{Loc: "lake", FishKey: "bad", Mode: "global", Weight: 30, Color: "#fff", DeepMinM: 8, Enabled: true},
	}
	if err := db.ReplaceFishPaintLoc(ctx, "lake", rows, "test"); err == nil {
		t.Fatal("replace should fail")
	}
	got, err := db.ListFishPaint(ctx, "lake")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].FishKey != "old" {
		t.Fatalf("failed replace did not preserve old rows: %+v", got)
	}
}

func TestUpdateFishActiveZoneEditRollsBackOnBoostFailure(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "active-zone-edit.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := db.SQL.Exec(`
		INSERT INTO fish_active_zone(loc,fish_key,mode,temp_weight,cells_json,epoch,reset_ts,updated_ts,manual,side,centers_json)
		VALUES('lake','carp','area',4,'[[0,0]]',1,0,0,0,3,'[[0,0]]');
		CREATE TRIGGER reject_boost_write
		BEFORE INSERT ON fish_active_boost
		BEGIN SELECT RAISE(ABORT,'boost failure'); END`); err != nil {
		t.Fatal(err)
	}
	weight := 9.0
	if err := db.UpdateFishActiveZoneEdit(ctx, "lake", "carp", &weight, nil, nil); err == nil {
		t.Fatal("edit should fail")
	}
	var tempWeight float64
	var manual int
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT temp_weight,manual FROM fish_active_zone WHERE loc='lake' AND fish_key='carp'`,
	).Scan(&tempWeight, &manual); err != nil {
		t.Fatal(err)
	}
	if tempWeight != 4 || manual != 0 {
		t.Fatalf("failed edit leaked partial update: temp_weight=%v manual=%d", tempWeight, manual)
	}
}

func TestSetFishPaintZoneConfigForKeysIsAtomic(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "zone-config-atomic.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, key := range []string{"good", "bad"} {
		p := FishPaint{Loc: "lake", FishKey: key, Mode: "area", Weight: 10, Color: "#fff",
			DeepMinM: 8, Enabled: true, Cells: [][3]int{{0, 0, 10}}, ZoneMode: "random"}
		if err := db.SaveFishPaint(ctx, &p, "test"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.SQL.Exec(`
		CREATE TRIGGER reject_zone_config
		BEFORE UPDATE ON fish_paint
		WHEN NEW.fish_key='bad'
		BEGIN SELECT RAISE(ABORT,'zone config failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := db.SetFishPaintZoneConfigForKeys(ctx, "lake", []string{"good", "bad"}, "fixed", [][2]int{{1, 1}}); err == nil {
		t.Fatal("group config update should fail")
	}
	var mode string
	if err := db.SQL.QueryRowContext(ctx,
		`SELECT zone_mode FROM fish_paint WHERE loc='lake' AND fish_key='good'`,
	).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "random" {
		t.Fatalf("failed group update leaked partial mode: %q", mode)
	}
}

func TestEcologyColumnMigrationsHandlePartialColumns(t *testing.T) {
	db := openCatchHistoryDBAtVersion(t, 90)
	if _, err := db.SQL.Exec(`ALTER TABLE fish_paint ADD COLUMN group_name TEXT NOT NULL DEFAULT ''`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	assertCount(t, db, `SELECT COUNT(*) FROM pragma_table_info('fish_paint') WHERE name='group_name'`, 1)
	assertCount(t, db, `SELECT COUNT(*) FROM pragma_table_info('fish_active_zone') WHERE name='side'`, 1)
}

func TestEcologyZoneEnabledBackfillSurvivesExistingColumn(t *testing.T) {
	db := openCatchHistoryDBAtVersion(t, 93)
	if _, err := db.SQL.Exec(`
		ALTER TABLE fish_paint ADD COLUMN zone_enabled INTEGER NOT NULL DEFAULT 1;
		INSERT INTO fish_paint(loc,fish_key,mode,weight,color,deep_min_m,cells_json,enabled,updated_ts,updated_by,group_name,zone_mode,zone_points_json)
		VALUES('lake','global','global',10,'#fff',8,'',1,0,'','','random','');`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	assertCount(t, db, `SELECT COUNT(*) FROM fish_paint WHERE fish_key='global' AND zone_enabled=0`, 1)
}

func TestFishActiveBoostDefaultsSeeded(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "boost-defaults.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	var presetCount int
	if err := db.SQL.QueryRow(`SELECT COUNT(*) FROM brush_weight_preset WHERE weight>0`).Scan(&presetCount); err != nil {
		t.Fatal(err)
	}
	if presetCount == 0 {
		t.Fatal("brush weight presets are empty")
	}
	assertCount(t, db, `
		SELECT COUNT(*)
		  FROM brush_weight_preset p
		  LEFT JOIN fish_active_boost b ON b.loc=p.loc AND b.fish_key=p.fish_key
		 WHERE p.weight>0 AND b.loc IS NULL`, 0)
	assertCount(t, db, `
		SELECT COUNT(*)
		  FROM brush_weight_preset p
		  JOIN fish_active_boost b ON b.loc=p.loc AND b.fish_key=p.fish_key
		 WHERE (p.weight<=5 AND (b.boost<>3 OR b.rarity_class<>1))
		    OR (p.weight>5 AND p.weight<=12 AND (b.boost<>6 OR b.rarity_class<>2))
		    OR (p.weight>12 AND (b.boost<>12 OR b.rarity_class<>4))`, 0)
}

func TestBaitFirstRollDefaultsOff(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "bait-first-default.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	var value string
	if err := db.SQL.QueryRow(`SELECT value FROM tunables WHERE key='bait_first_roll_enabled'`).Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value != "0" {
		t.Fatalf("bait_first_roll_enabled=%q, want 0", value)
	}
}

func TestFishActiveBoostFallsBackToCurrentPaintWeight(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "boost-fallback.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p := FishPaint{Loc: "custom-lake", FishKey: "rare", Mode: "global", Weight: 4, Color: "#fff", DeepMinM: 8, Enabled: true}
	if err := db.SaveFishPaint(ctx, &p, "test"); err != nil {
		t.Fatal(err)
	}
	boost, rarity, source, found := db.FishActiveBoostInfoFor(ctx, p.Loc, p.FishKey)
	if !found || boost != 3 || rarity != 1 || source != "fish_config_all_20261202_tier3_6_12" {
		t.Fatalf("fallback boost=%v rarity=%d source=%q found=%v", boost, rarity, source, found)
	}
}
