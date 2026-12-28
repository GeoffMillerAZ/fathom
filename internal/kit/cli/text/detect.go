// Copied from app-kit. Return a fix with: slipstock back app-kit

package text

import (
	"io"
	"os"
	"strconv"
	"strings"
)

// Options controls terminal rendering. A zero width produces plain, full values.
type Options struct {
	Width int
	Color bool
	Dark  bool
}

// Screen is a writer that stands for a terminal without colors, Columns wide. Give it
// to a command to show on a page what the command prints.
type Screen struct {
	io.Writer
	Columns int
}

// Detect reads the terminal size without writing to the stream. COLUMNS can
// override the width of a terminal. A pipe remains plain even if color is forced.
func Detect(w io.Writer, environ []string) Options {
	if screen, ok := w.(Screen); ok {
		return Options{Width: screen.Columns}
	}
	file, ok := w.(*os.File)
	if !ok {
		return Options{}
	}
	width, terminal := terminalWidth(file)
	if !terminal {
		return Options{}
	}
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			env[key] = value
		}
	}
	if n, err := strconv.Atoi(env["COLUMNS"]); err == nil && n > 0 {
		width = n
	}
	if width <= 0 {
		width = 80
	}
	dark := true
	if _, background, ok := strings.Cut(env["COLORFGBG"], ";"); ok {
		if n, err := strconv.Atoi(background[strings.LastIndex(background, ";")+1:]); err == nil {
			dark = n < 7 || n == 8
		}
	}
	forced := env["CLICOLOR_FORCE"] != "" && env["CLICOLOR_FORCE"] != "0"
	color := forced || (env["NO_COLOR"] == "" && env["TERM"] != "dumb")
	return Options{Width: width, Color: color, Dark: dark}
}
