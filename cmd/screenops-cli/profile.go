package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/profiles"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

// profileFlags are the flags of `profile` and `monitors`.
type profileFlags struct {
	name         string
	description  string
	unlisted     string
	fromCurrent  bool
	allowPartial bool
	yes          bool
	onConflict   string
}

// cliEnv is what the profile commands need.
type cliEnv struct {
	in      *bufio.Reader
	w       io.Writer
	mgr     *display.Manager
	applier *recovery.Applier
	store   profiles.Store
	opt     options
	cf      changeFlags
	pf      profileFlags
}

const profileUsage = "usage: screenops-cli profile list | show <profile> | create --from-current --name <name> [--description <text>] [--unlisted preserve|disable] | rename <profile> <new name> | duplicate <profile> <new name> | delete <profile> [--yes] | apply <profile> [--allow-partial] [--dry-run] [--timeout 15s] | match | export <file> [<profile>...] | import <file> [--on-conflict rename|replace|skip]"

var errUsage = errors.New("invalid arguments")

func cmdProfile(e cliEnv, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: %s", errUsage, profileUsage)
	}
	sub, args := args[0], args[1:]
	need := func(n int) error {
		if len(args) != n {
			return fmt.Errorf("%w: %s", errUsage, profileUsage)
		}
		return nil
	}
	switch sub {
	case "list":
		if err := need(0); err != nil {
			return err
		}
		return profileList(e)
	case "show":
		if err := need(1); err != nil {
			return err
		}
		return profileShow(e, args[0])
	case "create":
		if err := need(0); err != nil {
			return err
		}
		return profileCreate(e)
	case "rename", "duplicate":
		if err := need(2); err != nil {
			return err
		}
		return profileRenameOrCopy(e, args[0], args[1], sub == "duplicate")
	case "delete":
		if err := need(1); err != nil {
			return err
		}
		return profileDelete(e, args[0])
	case "apply":
		if err := need(1); err != nil {
			return err
		}
		return profileApply(e, args[0])
	case "match":
		if err := need(0); err != nil {
			return err
		}
		return profileMatch(e)
	case "export":
		if len(args) < 1 {
			return fmt.Errorf("%w: %s", errUsage, profileUsage)
		}
		return profileExport(e, args[0], args[1:])
	case "import":
		if err := need(1); err != nil {
			return err
		}
		return profileImport(e, args[0])
	}
	return fmt.Errorf("%w: unknown profile command %q; %s", errUsage, sub, profileUsage)
}

func snapshot(e cliEnv) (display.Snapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return e.mgr.Snapshot(ctx)
}

// listAll returns the readable profiles and reports unreadable files on w.
func listAll(e cliEnv) ([]profiles.Entry, error) {
	all, bad, err := e.store.List()
	if err != nil {
		return nil, err
	}
	for _, b := range bad {
		fmt.Fprintf(e.w, "warning: skipped unreadable profile %s\n", b)
	}
	return all, nil
}

type profileRow struct {
	Profile     profiles.Profile `json:"profile"`
	Current     bool             `json:"current"`
	ReadOnly    bool             `json:"readOnly,omitempty"`
	Warning     string           `json:"warning,omitempty"`
	Differences []string         `json:"differences,omitempty"`
}

func rows(e cliEnv) ([]profileRow, error) {
	all, err := listAll(e)
	if err != nil {
		return nil, err
	}
	snap, err := snapshot(e)
	if err != nil {
		return nil, err
	}
	out := make([]profileRow, 0, len(all))
	for _, en := range all {
		diffs := profiles.Differences(en.Profile, profiles.MatchProfile(en.Profile, snap))
		out = append(out, profileRow{Profile: en.Profile, Current: len(diffs) == 0, ReadOnly: en.ReadOnly, Warning: en.Warning, Differences: profiles.Strings(diffs)})
	}
	return out, nil
}

func profileList(e cliEnv) error {
	rs, err := rows(e)
	if err != nil {
		return err
	}
	if e.opt.json {
		return writeJSON(e.w, rs)
	}
	if len(rs) == 0 {
		fmt.Fprintln(e.w, `No profiles yet. Save the current layout with: screenops-cli profile create --from-current --name "Desktop"`)
		return nil
	}
	tw := tabwriter.NewWriter(e.w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "\tNAME\tID\tMONITORS\tUNLISTED\tNOTE")
	for _, r := range rs {
		mark := ""
		if r.Current {
			mark = "*"
		}
		on := 0
		for _, d := range r.Profile.Displays {
			if d.Enabled {
				on++
			}
		}
		note := r.Warning
		if r.ReadOnly {
			note = "read-only: " + note
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d (%d on)\t%s\t%s\n", mark, r.Profile.Name, short(r.Profile.ID), len(r.Profile.Displays), on, r.Profile.UnlistedPolicy, note)
	}
	tw.Flush()
	fmt.Fprintln(e.w, "* = matches the current configuration")
	return nil
}

type showJSON struct {
	Profile     profiles.Profile `json:"profile"`
	ReadOnly    bool             `json:"readOnly,omitempty"`
	Matches     []matchJSON      `json:"matches"`
	Unlisted    []string         `json:"unlisted,omitempty"`
	Problems    []string         `json:"problems,omitempty"`
	Differences []string         `json:"differences,omitempty"`
}

type matchJSON struct {
	Monitor    string   `json:"monitor"`
	Status     string   `json:"status"`
	Present    string   `json:"present,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

func profileShow(e cliEnv, query string) error {
	en, err := e.store.Find(query)
	if err != nil {
		return err
	}
	snap, err := snapshot(e)
	if err != nil {
		return err
	}
	p := en.Profile
	r := profiles.MatchProfile(p, snap)
	diffs := profiles.Differences(p, r)
	if e.opt.json {
		out := showJSON{Profile: p, ReadOnly: en.ReadOnly, Problems: profiles.Strings(r.Problems), Differences: profiles.Strings(diffs)}
		for _, mt := range r.Matches {
			mj := matchJSON{Monitor: mt.Display.Monitor.ID, Status: string(mt.Status), Reason: mt.Reason()}
			if mt.Monitor != nil {
				mj.Present = mt.Monitor.ID
			}
			for _, c := range mt.Candidates {
				mj.Candidates = append(mj.Candidates, c.ID)
			}
			out.Matches = append(out.Matches, mj)
		}
		for _, m := range r.Unlisted {
			out.Unlisted = append(out.Unlisted, m.ID)
		}
		return writeJSON(e.w, out)
	}
	fmt.Fprintf(e.w, "%s  (%s)\n", p.Name, p.ID)
	if p.Description != "" {
		fmt.Fprintln(e.w, p.Description)
	}
	if en.ReadOnly {
		fmt.Fprintln(e.w, "read-only:", en.Warning)
	}
	fmt.Fprintf(e.w, "Unlisted monitors: %s · updated %s\n\n", p.UnlistedPolicy, p.UpdatedAt.Local().Format(time.DateTime))
	tw := tabwriter.NewWriter(e.w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "MONITOR\tSTATE\tPRIMARY\tMODE\tORIENT.\tPOSITION\tNOW")
	for _, mt := range r.Matches {
		d := mt.Display
		state, mode, orient, pos := "off", "-", "-", "-"
		if d.Enabled {
			state = "on"
			if d.Mode != nil {
				mode = fmt.Sprintf("%dx%d @ %s", d.Mode.Width, d.Mode.Height, d.Mode.Refresh)
			}
			if d.Orientation != nil {
				orient = fmt.Sprintf("%d°", *d.Orientation)
			}
			if d.Position != nil {
				pos = fmt.Sprintf("%d,%d", d.Position.X, d.Position.Y)
			}
		}
		now := string(mt.Status)
		if mt.Status != profiles.MatchExact && mt.Reason() != "" {
			now += " — " + mt.Reason()
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", d, state, yesNo(d.Primary), mode, orient, pos, now)
	}
	tw.Flush()
	printReport(e.w, r)
	if len(diffs) == 0 {
		fmt.Fprintln(e.w, "\nThis profile matches the current configuration.")
	} else {
		fmt.Fprintln(e.w, "\nDifferences from the current configuration:")
		for _, d := range diffs {
			fmt.Fprintln(e.w, "  -", d)
		}
	}
	return nil
}

func printReport(w io.Writer, r profiles.Report) {
	for _, m := range r.Unlisted {
		fmt.Fprintf(w, "Not in this profile: %s (%s), %s\n", m.Name, m.ID, m.State)
	}
	for _, p := range r.Problems {
		fmt.Fprintln(w, "warning:", p)
	}
}

func profileCreate(e cliEnv) error {
	if !e.pf.fromCurrent || strings.TrimSpace(e.pf.name) == "" {
		return fmt.Errorf("%w: screenops-cli profile create --from-current --name <name> (only creating from the current configuration is supported)", errUsage)
	}
	snap, err := snapshot(e)
	if err != nil {
		return err
	}
	reg, err := e.store.LoadRegistry()
	if err != nil {
		return err
	}
	reg.Observe(snap, time.Now())
	if err := e.store.SaveRegistry(reg); err != nil {
		return err
	}
	p, err := profiles.FromSnapshot(snap, e.pf.name, reg.Labels(), time.Now())
	if err != nil {
		return err
	}
	p.Description = strings.TrimSpace(e.pf.description)
	p.UnlistedPolicy = profiles.UnlistedPolicy(e.pf.unlisted)
	if err := e.store.Save(p); err != nil {
		return err
	}
	if e.opt.json {
		return writeJSON(e.w, p)
	}
	fmt.Fprintf(e.w, "Saved profile %q (%s) with %d monitors.\n", p.Name, short(p.ID), len(p.Displays))
	return nil
}

func profileRenameOrCopy(e cliEnv, query, name string, duplicate bool) error {
	en, err := e.store.Find(query)
	if err != nil {
		return err
	}
	p := en.Profile
	now := time.Now().UTC()
	if duplicate {
		p.ID, p.CreatedAt = profiles.NewID(), now
		p.Displays = append([]profiles.Display(nil), p.Displays...)
	}
	old := p.Name
	p.Name, p.UpdatedAt = strings.TrimSpace(name), now
	if err := e.store.Save(p); err != nil {
		return err
	}
	if duplicate {
		fmt.Fprintf(e.w, "Copied %q to %q (%s).\n", old, p.Name, short(p.ID))
	} else {
		fmt.Fprintf(e.w, "Renamed %q to %q.\n", old, p.Name)
	}
	return nil
}

func profileDelete(e cliEnv, query string) error {
	en, err := e.store.Find(query)
	if err != nil {
		return err
	}
	if !e.pf.yes {
		fmt.Fprintf(e.w, "Delete profile %q (%s)? This removes its file and backup. [y/N] ", en.Profile.Name, short(en.Profile.ID))
		if !answerYes(e.in) {
			fmt.Fprintln(e.w, "Not deleted.")
			return nil
		}
	}
	if err := e.store.Delete(en.Profile.ID); err != nil {
		return err
	}
	fmt.Fprintf(e.w, "Deleted profile %q.\n", en.Profile.Name)
	return nil
}

func answerYes(in *bufio.Reader) bool {
	line, _ := in.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "s", "sim":
		return true
	}
	return false
}

// chooser asks in the terminal; EOF or an empty
// answer declines, so nothing is ever picked silently.
func chooser(in *bufio.Reader, w io.Writer) profiles.Chooser {
	return func(mt profiles.Match) (*display.Monitor, error) {
		fmt.Fprintf(w, "\n%s is %s: %s\n", mt.Display, mt.Status, mt.Reason())
		if mt.Status == profiles.MatchProbable {
			c := mt.Candidates[0]
			fmt.Fprintf(w, "Use %s (%s, %s)? [y/N] ", c.Name, c.ID, c.Identity.DevicePath)
			if answerYes(in) {
				return &c, nil
			}
			return nil, nil
		}
		for i, c := range mt.Candidates {
			fmt.Fprintf(w, "  %d) %s (%s) %s, %s\n", i+1, c.Name, c.ID, c.State, orDash(c.Identity.DevicePath))
		}
		fmt.Fprint(w, "Which one? [number, Enter = cancel] ")
		line, _ := in.ReadString('\n')
		n, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil || n < 1 || n > len(mt.Candidates) {
			return nil, nil
		}
		return &mt.Candidates[n-1], nil
	}
}

func profileApply(e cliEnv, query string) error {
	en, err := e.store.Find(query)
	if err != nil {
		return err
	}
	if en.ReadOnly {
		return fmt.Errorf("%w (%s)", profiles.ErrReadOnly, en.Warning)
	}
	snap, err := snapshot(e)
	if err != nil {
		return err
	}
	p := en.Profile
	r := profiles.MatchProfile(p, snap)
	printReport(e.w, r)
	if r.NeedsChoice() {
		if err := r.Resolve(chooser(e.in, e.w)); err != nil {
			return err
		}
	}
	d, skipped, err := profiles.Desired(p, r, e.pf.allowPartial)
	for _, s := range skipped {
		fmt.Fprintln(e.w, "skipped:", s)
	}
	for _, st := range profiles.InputSteps(p, r) {
		// Input switching runs in the app only; say so, never drop it silently.
		fmt.Fprintf(e.w, "skipped: %s: input 0x%02X — the CLI does not switch inputs; apply this profile from the app\n", st.Label, st.Value)
	}
	if err != nil {
		return err
	}
	if len(profiles.Differences(p, r)) == 0 {
		fmt.Fprintf(e.w, "Profile %q is already the current configuration.\n", p.Name)
		return nil
	}
	fmt.Fprintf(e.w, "Applying profile %q.\n", p.Name)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return runChange(ctx, e.in, e.w, e.applier, d, e.cf, e.opt.json)
}

func profileMatch(e cliEnv) error {
	rs, err := rows(e)
	if err != nil {
		return err
	}
	if e.opt.json {
		return writeJSON(e.w, rs)
	}
	var current []string
	for _, r := range rs {
		if r.Current {
			current = append(current, r.Profile.Name)
		}
	}
	switch len(current) {
	case 0:
		fmt.Fprintln(e.w, "No saved profile matches the current configuration.")
	case 1:
		fmt.Fprintf(e.w, "Current profile: %s\n", current[0])
	default:
		fmt.Fprintf(e.w, "Current configuration matches: %s\n", strings.Join(current, ", "))
	}
	for _, r := range rs {
		if !r.Current {
			fmt.Fprintf(e.w, "  %s: %d difference(s), e.g. %s\n", r.Profile.Name, len(r.Differences), r.Differences[0])
		}
	}
	return nil
}

const monitorsUsage = "usage: screenops-cli monitors list | rename <monitor> <nickname> (empty nickname clears it)"

func cmdMonitors(e cliEnv, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: %s", errUsage, monitorsUsage)
	}
	snap, err := snapshot(e)
	if err != nil {
		return err
	}
	reg, err := e.store.LoadRegistry()
	if err != nil {
		return err
	}
	reg.Observe(snap, time.Now())
	switch {
	case args[0] == "list" && len(args) == 1:
		if err := e.store.SaveRegistry(reg); err != nil {
			return err
		}
		if e.opt.json {
			return writeJSON(e.w, reg)
		}
		connected := map[string]display.State{}
		for _, m := range snap.Monitors {
			connected[m.ID] = m.State
		}
		tw := tabwriter.NewWriter(e.w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "NICKNAME\tID\tNAME\tNOW\tLAST SEEN")
		for _, k := range reg.Monitors {
			now := string(connected[k.Ref.ID])
			if now == "" {
				now = "not connected"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", orDash(k.Nickname), k.Ref.ID, k.Ref.Name, now, k.LastSeen.Local().Format(time.DateTime))
		}
		return tw.Flush()
	case args[0] == "rename" && len(args) == 3:
		k, err := reg.Rename(args[1], args[2])
		if err != nil {
			return err
		}
		if err := e.store.SaveRegistry(reg); err != nil {
			return err
		}
		if k.Nickname == "" {
			fmt.Fprintf(e.w, "Cleared the nickname of %s.\n", k.Ref.ID)
		} else {
			fmt.Fprintf(e.w, "%s is now %q. New profiles use this name; existing ones keep theirs.\n", k.Ref.ID, k.Nickname)
		}
		return nil
	}
	return fmt.Errorf("%w: %s", errUsage, monitorsUsage)
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func profileExport(e cliEnv, path string, queries []string) error {
	var ps []profiles.Profile
	if len(queries) == 0 {
		all, err := listAll(e)
		if err != nil {
			return err
		}
		for _, en := range all {
			ps = append(ps, en.Profile)
		}
	}
	for _, q := range queries {
		en, err := e.store.Find(q)
		if err != nil {
			return err
		}
		ps = append(ps, en.Profile)
	}
	if len(ps) == 0 {
		return fmt.Errorf("%w: no profiles to export", profiles.ErrNotFound)
	}
	reg, err := e.store.LoadRegistry()
	if err != nil {
		return err
	}
	if err := profiles.WriteExport(path, profiles.BuildExport(ps, reg, time.Now())); err != nil {
		return err
	}
	fmt.Fprintf(e.w, "Exported %d profile(s) to %s.\n", len(ps), path)
	return nil
}

func profileImport(e cliEnv, path string) error {
	policy := profiles.ConflictPolicy(e.pf.onConflict)
	switch policy {
	case profiles.ConflictFail, profiles.ConflictRename, profiles.ConflictReplace, profiles.ConflictSkip:
	default:
		return fmt.Errorf("%w: --on-conflict must be rename, replace or skip", errUsage)
	}
	ex, err := profiles.ReadExport(path)
	if err != nil {
		return err
	}
	res, err := e.store.Import(ex, policy, time.Now())
	if e.opt.json && err == nil {
		return writeJSON(e.w, res)
	}
	for _, r := range res {
		fmt.Fprintf(e.w, "%s: %s (%s)\n", r.Action, r.Name, short(r.ID))
	}
	return err
}
