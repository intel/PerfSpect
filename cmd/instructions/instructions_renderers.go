// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package instructions

import (
	"fmt"
	htmltemplate "html/template"
	"strings"

	"perfspect/internal/report"
	"perfspect/internal/table"
)

// Columns rendered in a monospace face, because they hold symbol names or assembly.
var monospaceColumns = map[string]bool{
	"Symbol": true,
}

// registerPressureHTMLRenderer renders the register-pressure tables, keeping line breaks
// in the DSOs cell.
func registerPressureHTMLRenderer(tableValues table.TableValues, targetName string) string {
	if len(tableValues.Fields) == 0 || len(tableValues.Fields[0].Values) == 0 {
		return `<p>` + htmltemplate.HTMLEscapeString(tableValues.NoDataFound) + `</p>`
	}

	headers := make([]string, 0, len(tableValues.Fields))
	descriptions := make([]string, 0, len(tableValues.Fields))
	for _, field := range tableValues.Fields {
		headers = append(headers, field.Name)
		descriptions = append(descriptions, field.Description)
	}

	var (
		values           [][]string
		tableValueStyles [][]string
	)
	for row := range tableValues.Fields[0].Values {
		rowValues := make([]string, 0, len(tableValues.Fields))
		rowStyles := make([]string, 0, len(tableValues.Fields))
		for _, field := range tableValues.Fields {
			value := field.Values[row]
			escaped := htmltemplate.HTMLEscapeString(value)

			style := ""
			switch {
			case field.Name == "DSOs":
				// Stored on one line for the text formats; expand to one DSO per line
				// here. Replacing after escaping is safe: the separator contains no
				// characters that HTML escaping alters.
				escaped = strings.ReplaceAll(escaped, cellListSeparator, "\n")
				style = "font-family:monospace;white-space:pre-wrap"
			case monospaceColumns[field.Name]:
				style = "font-family:monospace"
			}
			rowValues = append(rowValues, escaped)
			rowStyles = append(rowStyles, style)
		}
		values = append(values, rowValues)
		tableValueStyles = append(tableValueStyles, rowStyles)
	}

	// Descriptions must be passed explicitly: RenderHTMLTable supplies none, which would
	// drop every column's hover text that this table takes care to define.
	return report.RenderHTMLTableWithDescriptions(headers, descriptions, values, "pure-table pure-table-striped", tableValueStyles)
}

// bySymbolDescription sits outside the collapsed by-symbol table, saying when it is worth
// expanding.
const bySymbolDescription = "Symbols that appear in more than one location (several " +
	"processes, DSOs, or JIT recompilations of the same method) are combined into one row " +
	"below. If no symbol is shared, this table repeats Register Pressure above."

// registerPressureBySymbolHTMLRenderer collapses the by-symbol table by default, since it
// only differs from the Register Pressure table when a symbol is shared.
func registerPressureBySymbolHTMLRenderer(tableValues table.TableValues, targetName string) string {
	if len(tableValues.Fields) == 0 || len(tableValues.Fields[0].Values) == 0 {
		return registerPressureHTMLRenderer(tableValues, targetName)
	}
	return fmt.Sprintf(`<p>%s</p><details><summary class="pure-button" style="margin-bottom:0.5em">Show / hide table (%d symbols)</summary>%s</details>`,
		htmltemplate.HTMLEscapeString(bySymbolDescription), len(tableValues.Fields[0].Values),
		registerPressureHTMLRenderer(tableValues, targetName))
}

// collectionInfoHTMLRenderer renders the collection summary as name/value rows. It exists
// to preserve line breaks in multi-line fields, which the default renderer collapses.
func collectionInfoHTMLRenderer(tableValues table.TableValues, targetName string) string {
	var (
		values           [][]string
		tableValueStyles [][]string
	)
	for _, field := range tableValues.Fields {
		value := ""
		if len(field.Values) > 0 {
			value = field.Values[0]
		}
		values = append(values, []string{
			report.CreateFieldNameWithDescription(field.Name, field.Description),
			htmltemplate.HTMLEscapeString(value),
		})
		tableValueStyles = append(tableValueStyles, []string{
			"font-weight:bold;white-space:nowrap",
			"white-space:pre-wrap;font-family:monospace",
		})
	}
	return report.RenderHTMLTable([]string{}, values, "pure-table pure-table-striped", tableValueStyles)
}
