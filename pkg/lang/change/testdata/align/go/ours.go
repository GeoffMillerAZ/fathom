package shop

const (
	Red = iota + 1
	Green
	Blue
)

var limit, floor = 20, 1

// Cart holds lines.
type Cart struct {
	Lines []string
	Total int
}

// Add appends a line.
func (c *Cart) Add(line string) {
	c.Lines = append(c.Lines, line)
}

func (c *Cart) Len() int { return len(c.Lines) }

func price() int { return 3 }

func tax() int { return 4 }
