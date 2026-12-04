package main

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/nycholasmarques/screenops/internal/templates"
)

const templateUsage = "usage: screenops-cli template list [--json]"

// cmdTemplate lists the profile templates. Creating a profile from a
// template needs choices (which monitor plays each role), so it is done in
// the app.
func cmdTemplate(w io.Writer, dir string, asJSON bool, args []string) error {
	if len(args) != 1 || args[0] != "list" {
		return fmt.Errorf("%w: %s", errUsage, templateUsage)
	}
	c, err := templates.Load(dir)
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(w, c)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tMONITORS\tSOURCE\tROLES")
	for _, t := range c.Templates {
		var roles []string
		for _, s := range t.Slots {
			r := s.Label + ": "
			switch {
			case s.ShowsThisPC() && s.Primary:
				r += "this PC, primary"
			case s.ShowsThisPC() && s.Enabled:
				r += "this PC"
			case s.ShowsThisPC():
				r += "off"
			default:
				r += s.Device + " (off in Windows)"
			}
			roles = append(roles, r)
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\n", t.ID, t.Name, t.Monitors(), t.Source, strings.Join(roles, "; "))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(w, "\nYour templates: %s\n", dir)
	for _, p := range c.Problems {
		fmt.Fprintf(w, "not used: %s — %s\n", p.Path, p.Reason)
	}
	return nil
}
