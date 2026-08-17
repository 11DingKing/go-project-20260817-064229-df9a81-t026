// Package report renders simulation results as human-readable tables and
// ASCII trend charts, and exports machine-readable CSV. All output is
// deterministic given the same input.
package report

import (
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strings"

	"evimpact/internal/sim"
	"evimpact/internal/stats"
)

// Table is a labeled grid of string cells.
type Table struct {
	Title   string
	Headers []string
	Rows    [][]string
}

// Tables bundles the three mandated comparison tables.
type Tables struct {
	Registration Table
	Production   Table
	Employment   Table
}

// BuildTables assembles the registration-share, production-structure and
// employment-change tables from the simulation result.
func BuildTables(res *sim.Result, st *stats.Result) *Tables {
	rows := append([]sim.Row(nil), res.Rows...)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Country != rows[j].Country {
			return rows[i].Country < rows[j].Country
		}
		return rows[i].Year < rows[j].Year
	})

	t := &Tables{
		Registration: Table{
			Title:   "Registration Share by Country",
			Headers: []string{"Country", "Year", "TotalReg", "BEV%", "PHEV%", "EV%"},
		},
		Production: Table{
			Title:   "Production Structure by Country",
			Headers: []string{"Country", "Year", "TotalProd", "EVProd", "EVProd%"},
		},
		Employment: Table{
			Title:   "Employment Change by Country",
			Headers: []string{"Country", "Year", "Employment", "EmpChg%"},
		},
	}
	for _, r := range rows {
		t.Registration.Rows = append(t.Registration.Rows, []string{
			r.Country, itoa(r.Year), ftoa(r.TotalReg, 0),
			pct(r.BevShare), pct(r.PhevShare), pct(r.EvShare),
		})
		t.Production.Rows = append(t.Production.Rows, []string{
			r.Country, itoa(r.Year), ftoa(r.TotalProd, 0),
			ftoa(r.EvProd, 0), pct(r.EvProd / maxf(r.TotalProd, 1)),
		})
		t.Employment.Rows = append(t.Employment.Rows, []string{
			r.Country, itoa(r.Year), ftoa(r.Emp, 0), pct(r.EmpChgPct),
		})
	}
	return t
}

// RenderTable writes a table as aligned text to w.
func RenderTable(w io.Writer, t Table) error {
	widths := make([]int, len(t.Headers))
	for i, h := range t.Headers {
		widths[i] = len(h)
	}
	for _, row := range t.Rows {
		for i, c := range row {
			if len(c) > widths[i] {
				widths[i] = len(c)
			}
		}
	}
	fmt.Fprintln(w, t.Title)
	fmt.Fprintln(w, separator(widths))
	fmt.Fprintln(w, paddedRow(t.Headers, widths))
	fmt.Fprintln(w, separator(widths))
	for _, row := range t.Rows {
		fmt.Fprintln(w, paddedRow(row, widths))
	}
	fmt.Fprintln(w, separator(widths))
	return nil
}

// TrendChart renders a per-country ASCII bar chart of EV share over the
// projected years.
func TrendChart(w io.Writer, res *sim.Result) error {
	grouped := groupRows(res.Rows)
	countries := make([]string, 0, len(grouped))
	for c := range grouped {
		countries = append(countries, c)
	}
	sort.Strings(countries)

	fmt.Fprintln(w, "EV Penetration Trend (ASCII bar = share of registrations)")
	for _, c := range countries {
		rows := grouped[c]
		sort.Slice(rows, func(i, j int) bool { return rows[i].Year < rows[j].Year })
		fmt.Fprintf(w, "\n%s\n", c)
		for _, r := range rows {
			bars := int(r.EvShare*50 + 0.5)
			if bars > 50 {
				bars = 50
			}
			fmt.Fprintf(w, "  %d |%s %s\n", r.Year, strings.Repeat("█", bars), pct(r.EvShare))
		}
	}
	return nil
}

// WriteCSV exports all table rows to a CSV writer.
func WriteCSV(w io.Writer, t *Tables) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(t.Registration.Headers); err != nil {
		return err
	}
	for _, row := range t.Registration.Rows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Write([]string{""})
	if err := cw.Write(t.Production.Headers); err != nil {
		return err
	}
	for _, row := range t.Production.Rows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Write([]string{""})
	if err := cw.Write(t.Employment.Headers); err != nil {
		return err
	}
	for _, row := range t.Employment.Rows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func groupRows(rows []sim.Row) map[string][]sim.Row {
	m := map[string][]sim.Row{}
	for _, r := range rows {
		m[r.Country] = append(m[r.Country], r)
	}
	return m
}

func separator(widths []int) string {
	var b strings.Builder
	for _, w := range widths {
		b.WriteString(strings.Repeat("-", w+2))
		b.WriteString("+")
	}
	return "+" + b.String()
}

func paddedRow(cells []string, widths []int) string {
	var b strings.Builder
	for i, c := range cells {
		pad := widths[i] - len(c)
		b.WriteString(" ")
		b.WriteString(c)
		b.WriteString(strings.Repeat(" ", pad))
		b.WriteString(" |")
	}
	return "|" + b.String()
}

func pct(v float64) string {
	return fmt.Sprintf("%.1f%%", v*100)
}

func ftoa(v float64, dec int) string {
	return fmt.Sprintf("%.*f", dec, v)
}

func itoa(v int) string {
	return fmt.Sprintf("%d", v)
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
