package store

import (
	"path/filepath"
	"strings"
	"testing"

	"DebrisLedger/internal/model"
	"DebrisLedger/internal/strictjson"
)

func replayScenario() *model.Scenario {
	sc := &model.Scenario{
		Label: "replay-regression", EpochSeconds: 0, HorizonSeconds: 86400,
		Objects: []model.CatalogObject{{
			ID: "obj-replay", Name: "Object replay", Class: model.ClassRocketBody, MassKg: 1400, AreaM2: 12,
			Orbit:             model.Orbit{AltitudeKm: 705, InclinationDeg: 98, RAANDeg: 210, ArgLatDeg: 20, EpochSeconds: 0},
			TumbleRateDegPerS: 1, AttachPoint: "adapter-ring",
		}},
		Assets: []model.Asset{{
			ID: "asset-replay", Name: "Asset replay", MassKg: 900, AreaM2: 7,
			Orbit:       model.Orbit{AltitudeKm: 552, InclinationDeg: 53, RAANDeg: 84, ArgLatDeg: 12, EpochSeconds: 0},
			Maneuver:    model.ManeuverCapability{DeltaVBudgetMps: 10, ThrusterType: model.ThrusterChemical, MinLeadTimeS: 3600, MaxBurnsPerDay: 4},
			Criticality: 4,
		}},
		ScreeningVolumes: []model.ScreeningVolume{
			{Name: "standard", RadialKm: 2, InTrackKm: 25, CrossTrackKm: 2},
		},
	}
	sc.Sort()
	return sc
}

func replayStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "store"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := st.Ingest(replayScenario(), "cfg"); err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	return st
}

// TestCatalogueReplayRefusesAnUnusableScenario appends one further catalogue
// record whose orbit lies outside the band the model supports. Last-record-wins
// replay therefore reconstructs a scenario that cannot be screened.
func TestCatalogueReplayRefusesAnUnusableScenario(t *testing.T) {
	st := replayStore(t)

	if _, err := st.Scenario(); err != nil {
		t.Fatalf("the freshly ingested catalogue must replay: %v", err)
	}
	clean, err := st.Verify()
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !clean.OK || !clean.CatalogueOK {
		t.Fatalf("a freshly ingested store must verify, got ok=%t catalogue_ok=%t findings %v",
			clean.OK, clean.CatalogueOK, clean.Findings)
	}

	obj := replayScenario().Objects[0]
	obj.Orbit.AltitudeKm = 12
	line, err := strictjson.MarshalCompact(Record{
		Sequence:     99,
		Kind:         KindObject,
		EpochSeconds: obj.Orbit.EpochSeconds,
		Object:       &obj,
	})
	if err != nil {
		t.Fatalf("MarshalCompact: %v", err)
	}
	if err := AppendLine(st.CatalogPath(), line); err != nil {
		t.Fatalf("AppendLine: %v", err)
	}

	records, err := st.Records()
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	if len(records) != 5 {
		t.Fatalf("expected five catalogue records after the append, got %d", len(records))
	}

	sc, err := st.Scenario()
	if err == nil {
		t.Fatalf("a catalogue that replays into an unusable scenario must be refused, got %d object(s) with altitude %v km",
			len(sc.Objects), sc.Objects[0].Orbit.AltitudeKm)
	}
	if !strings.Contains(err.Error(), "altitude_km") {
		t.Fatalf("the failure should point at the offending field, got %v", err)
	}

	v, err := st.Verify()
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if v.CatalogueOK {
		t.Fatalf("the catalogue check must fail, got catalogue_ok=%t with findings %v", v.CatalogueOK, v.Findings)
	}
	if v.OK {
		t.Fatalf("the store must not verify while its catalogue is unusable, got ok=%t with findings %v", v.OK, v.Findings)
	}
	if len(v.Findings) == 0 {
		t.Fatal("a finding must explain the failure")
	}
}
