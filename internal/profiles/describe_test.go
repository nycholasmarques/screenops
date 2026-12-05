package profiles

import (
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
)

// The English lines are what the CLI prints and the JSON output carries;
// they must not change with the move to structured data.
func TestEnglishLines(t *testing.T) {
	hz, o := 59.94, display.Orientation(90)
	size := display.Size{Width: 2560, Height: 1440}
	d := func(k DifferenceKind) Difference { return Difference{Kind: k, Monitor: "Side", MonitorID: "ID"} }
	with := func(x Difference, f func(*Difference)) Difference { f(&x); return x }
	for _, tc := range []struct {
		got  string
		want string
	}{
		{d(DiffNotConnected).String(), "Side (ID): not connected"},
		{with(d(DiffUnconfirmed), func(x *Difference) { x.Status = MatchProbable }).String(), "Side (ID): probable match"},
		{with(d(DiffEnabled), func(x *Difference) { x.Now = true }).String(), "Side (ID): enabled is true, profile wants false"},
		{d(DiffPrimary).String(), "Side (ID): primary is false, profile wants true"},
		{with(d(DiffResolution), func(x *Difference) { x.Size = &size }).String(), "Side (ID): resolution differs (profile 2560x1440)"},
		{with(d(DiffRefresh), func(x *Difference) { x.Hz = &hz }).String(), "Side (ID): refresh differs (profile 59.94 Hz)"},
		{with(d(DiffOrientation), func(x *Difference) { x.Orientation = &o }).String(), "Side (ID): orientation differs (profile 90°)"},
		{with(d(DiffPosition), func(x *Difference) { x.At, x.Want = &display.Point{X: 0, Y: 0}, &display.Point{X: -1440, Y: 0} }).String(), "Side (ID): position 0,0, profile -1440,0"},
		{d(DiffUnlistedActive).String(), "Side (ID): active, profile disables unlisted monitors"},
		{MatchReason{Kind: ReasonIdentical}.String(), "identical monitors cannot be told apart"},
		{MatchReason{Kind: ReasonCandidates, Count: 2}.String(), "2 connected monitors of the same model could be this one"},
		{MatchReason{Kind: ReasonSameModel, SavedNative: &size, NowNative: &display.Size{Width: 1920, Height: 1080}}.String(),
			"same model, different ID; native resolution differs (2560x1440 saved, 1920x1080 now)"},
		{ModeProblem{Monitor: "Side", MonitorID: "ID", Size: size}.String(), "Side (ID): 2560x1440 is not in the monitor's mode list"},
		{ModeProblem{Monitor: "Side", MonitorID: "ID", Size: size, Hz: &hz}.String(), "Side (ID): 59.94 Hz is not available at 2560x1440"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}
