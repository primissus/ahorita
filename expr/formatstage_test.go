package expr

import "testing"

func TestFormatStage(t *testing.T) {
	ctx := refCtx(t)
	tests := []struct {
		input string
		opts  Options
		want  string
		wantS string
	}{
		{"today, format dd-MM-yyyy", Options{}, "14-11-2026", ""},
		{"today | format dd/MM/yy", Options{}, "14/11/26", ""},
		{"today, format 'EEE, MMM d'", Options{}, "Sat, Nov 14", ""},
		{"today, format EEE, MMM d", Options{}, "Sat, Nov 14", ""},
		{"today, format human", Options{}, "Sat, Nov 14, 2026", ""},
		{"today, format short", Options{}, "11-14-2026", ""},
		{"now, format iso", Options{Pattern: "human"}, "2026-11-14T14:30:00-06:00", ""}, // overrides -f
		{"today, format json", Options{}, "2026-11-14", "json"},
		{"today, format yaml", Options{Pattern: "human"}, "2026-11-14", "yaml"},
		{"today + 1d, format unix", Options{}, "1794774600", ""},
		{"today", Options{Pattern: "dd-MM-yyyy"}, "14-11-2026", ""}, // -f still works without the stage
	}
	for _, tc := range tests {
		res := Run(tc.input, ctx, tc.opts, false)
		if res.Error != nil {
			t.Errorf("%q: error %+v", tc.input, res.Error)
			continue
		}
		if res.Text != tc.want || res.Structured != tc.wantS {
			t.Errorf("%q: got %q/%q, want %q/%q", tc.input, res.Text, res.Structured, tc.want, tc.wantS)
		}
	}
	if res := Run("today, format", ctx, Options{}, false); res.Error == nil {
		t.Error("empty format: want error")
	}
	if res := Run("today, format qqqq", ctx, Options{}, false); res.Error == nil {
		t.Error("bad pattern: want error")
	}
	if v, err := Eval("today, format iso", ctx); err != nil || v.Kind != KDate {
		t.Errorf("Eval with format stage: %v %v", v.Kind, err)
	}
}
