// Package textwrap breaks text into lines of a bounded width.
package textwrap

import "strings"

// Wrap splits s into lines no longer than width, breaking at spaces.
func Wrap(s string, width int) []string {
	var lines []string
	var line string
	for word := range strings.FieldsSeq(s) {
		if line != "" && len(line)+1+len(word) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
