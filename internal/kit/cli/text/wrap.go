// Copied from app-kit. Return a fix with: slipstock back app-kit

package text

import (
	"strings"
	"unicode/utf8"
)

// Each tone has its own mark, so it can be told apart without color.
var marks = map[string]string{
	"positive": "●", "danger": "◆", "caution": "▲", "info": "■", "accent": "●", "muted": "○", "unknown": "◇",
}

// Sign is the mark of a tone, or "" for a tone without one.
func Sign(tone string) string { return marks[tone] }

// Mark is the painted sign of a tone and a space, or nothing for a tone without one.
func Mark(tone string, o Options) string {
	if m := marks[tone]; m != "" {
		return Paint(m, tone, o) + " "
	}
	return ""
}

// Wrap breaks text at spaces, and inside a word only when the word alone is wider
// than a line. Line breaks in the text count as spaces. A line is
// at most 88 columns, because longer ones are hard to read. Without a width, as in a file or for an
// agent, it has 88.
func Wrap(s string, width int) []string {
	if width <= 0 {
		width = 88
	}
	width = max(min(width, 88), 2)
	spaced := strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(s)
	var lines []string
	line := ""
	for _, word := range strings.Fields(Clean(spaced)) {
		if line != "" && StringWidth(line)+1+StringWidth(word) > width {
			lines, line = append(lines, line), ""
		}
		if line != "" {
			line += " "
		}
		line += word
		for StringWidth(line) > width {
			cut := 0
			for i, r := range line {
				end := i + utf8.RuneLen(r)
				if StringWidth(line[:end]) > width {
					break
				}
				cut = end
			}
			if cut == 0 {
				break
			}
			lines, line = append(lines, line[:cut]), line[cut:]
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
