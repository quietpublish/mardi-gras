package gastown

import (
	"context"
	"errors"
	"testing"
)

// Every operation a driver answers with ErrUnsupported has a Feature the
// driver reports false for, so the UI can hide it instead of showing the
// error (mg-bfy.15). Gas City had eight such operations and no Feature for
// any of them.
func TestDriverSupportsMatchesErrUnsupported(t *testing.T) {
	ctx := context.Background()
	ops := []struct {
		feature Feature
		name    string
		call    func(Driver) error
	}{
		{FeatureUnsling, "Unsling", func(d Driver) error { return d.Unsling(ctx, "x") }},
		{FeatureCascadeClose, "CascadeClose", func(d Driver) error { return d.CascadeClose(ctx, "x") }},
		{FeatureConvoyLand, "ConvoyLand", func(d Driver) error { return d.ConvoyLand(ctx, "x") }},
		{FeatureConvoyWatch, "ConvoyWatch", func(d Driver) error { return d.ConvoyWatch(ctx, "x") }},
		{FeatureConvoyWatch, "ConvoyUnwatch", func(d Driver) error { return d.ConvoyUnwatch(ctx, "x") }},
		{FeatureMolecule, "MoleculeDAG", func(d Driver) error { _, err := d.MoleculeDAG(ctx, "x"); return err }},
		{FeatureMolecule, "MoleculeProgress", func(d Driver) error { _, err := d.MoleculeProgress(ctx, "x"); return err }},
		{FeatureMolecule, "MoleculeStepDone", func(d Driver) error { _, err := d.MoleculeStepDone(ctx, "x"); return err }},
		{FeatureVitals, "Vitals", func(d Driver) error { _, err := d.Vitals(ctx); return err }},
		{FeatureCosts, "Costs", func(d Driver) error { _, err := d.Costs(ctx); return err }},
		{FeaturePatrol, "PatrolScan", func(d Driver) error { _, err := d.PatrolScan(ctx); return err }},
	}
	gc, err := NewGCDriver("http://127.0.0.1:1", "c")
	if err != nil {
		t.Fatalf("NewGCDriver: %v", err)
	}
	for _, op := range ops {
		unsupported := errors.Is(op.call(gc), ErrUnsupported)
		if unsupported && gc.Supports(op.feature) {
			t.Errorf("GCDriver.%s returns ErrUnsupported but Supports says yes", op.name)
		}
		// Gas Town shells out for every one of these; it must claim them all.
		if !NewGTDriver().Supports(op.feature) {
			t.Errorf("GTDriver does not claim the feature for %s", op.name)
		}
	}
}
