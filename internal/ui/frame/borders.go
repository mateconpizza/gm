package frame

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var ErrInvalidBorder = errors.New("invalid border")

type FrameBorders struct {
	Header, Row, Mid, Footer string
}

func NewBorders(header, row, mid, footer string) *FrameBorders {
	return &FrameBorders{
		Header: header,
		Row:    row,
		Mid:    mid,
		Footer: footer,
	}
}

type Border string

func (b Border) String() string { return string(b) }

const (
	// BorderDefault uses the default ASCII-like border.
	//
	//	header: +
	//	row:    |
	//	mid:    +
	//	footer: +
	BorderDefault Border = "default"

	// BorderRoundedCorner uses rounded Unicode corners.
	//
	//	header: ╭─
	//	row:    │
	//	mid:    ├─
	//	footer: ╰─
	BorderRoundedCorner Border = "rounded"

	// BorderASCII uses plain ASCII characters.
	//
	//	header: +-
	//	row:    |
	//	mid:    +-
	//	footer: +-
	BorderASCII Border = "ascii"

	// BorderDotted uses ASCII dots.
	//
	//	header: ..
	//	row:    .
	//	mid:    ..
	//	footer: ..
	BorderDotted Border = "dotted"

	// BorderMidDotted uses middle dot characters.
	//
	//	header: ··
	//	row:    ·
	//	mid:    ··
	//	footer: ··
	BorderMidDotted Border = "mid-dotted"

	// BorderDouble uses double-line Unicode characters.
	//
	//	header: ╔═
	//	row:    ║
	//	mid:    ╠═
	//	footer: ╚═
	BorderDouble Border = "double"

	// BorderDoubleLeft uses Art Deco-inspired Unicode characters.
	//
	//	header: ╓─
	//	row:    ║
	//	mid:    ╠─
	//	footer: ╙─
	BorderDoubleLeft Border = "double-left"

	// BorderSingle uses single-line Unicode characters.
	//
	//	header: ┌─
	//	row:    │
	//	mid:    ├─
	//	footer: └─
	BorderSingle Border = "single"

	// BorderSimple uses simple ASCII characters.
	//
	//	header: -
	//	row:    |
	//	mid:    -
	//	footer: -
	BorderSimple Border = "simple"

	// BorderBlockSmall uses small block characters.
	//
	//	header: ▪
	//	row:    │
	//	mid:    ▪
	//	footer: ▪
	BorderBlockSmall Border = "block-small"

	// BorderBlockSmall2 uses small block characters with an ASCII separator.
	//
	//	header: ▪
	//	row:    |
	//	mid:    ▪
	//	footer: ▪
	BorderBlockSmall2 Border = "block-small-2"

	// NoBorder disables border characters.
	NoBorder Border = "none"

	// BorderDashed uses dashed ASCII characters.
	//
	//	header: --
	//	row:    |
	//	mid:    --
	//	footer: --
	BorderDashed Border = "dashed"

	// BorderDashedRounded uses dashed rounded ASCII characters.
	//
	//	header: ╭╌
	//	row:    ┆
	//	mid:    ├╌
	//	footer: ╰╌
	BorderDashedRounded Border = "dashed-rounded"

	// BorderHeavy uses heavy-line Unicode characters.
	//
	//	header: ┏━
	//	row:    ┃
	//	mid:    ┣━
	//	footer: ┗━
	BorderHeavy Border = "heavy"

	// BorderPlusSign uses plus signs as border markers.
	//
	//	header: +
	//	row:    |
	//	mid:    +
	//	footer: +
	BorderPlusSign Border = "plus-sign"

	// BorderDiamond uses solid diamond decorations.
	//
	//	header: ◆─
	//	row:    │
	//	mid:    ├─
	//	footer: ◆─
	BorderDiamond Border = "diamond"

	// BorderHollowDiamond uses hollow diamond decorations.
	//
	//	header: ◇─
	//	row:    │
	//	mid:    ├─
	//	footer: ◇─
	BorderHollowDiamond Border = "diamond-hollow"

	// BorderCircle uses solid circle decorations.
	//
	//	header: ●─
	//	row:    │
	//	mid:    ├─
	//	footer: ●─
	BorderCircle Border = "circle"

	// BorderChevron uses chevron decorations.
	//
	//	header: ›─
	//	row:    │
	//	mid:    ├─
	//	footer: ›─
	BorderChevron Border = "chevron"

	// BorderComment.
	//
	//	header: #
	//	row:    #
	//	mid:    #
	//	footer: #
	BorderComment Border = "comment"

	// BorderSlash.
	//
	//	header: //
	//	row:    //
	//	mid:    //
	//	footer: //
	BorderSlash Border = "slash"

	// BorderTree.
	//
	//	header: ┌
	//	row:    │
	//	mid:    ├
	//	footer: └
	BorderTree Border = "tree"

	// BorderBar.
	//
	//	header: ┃
	//	row:    ┃
	//	mid:    ┃
	//	footer: ┃
	BorderBar Border = "bar"

	// BorderBarHeavy.
	//
	//	header: ▎
	//	row:    ▎
	//	mid:    ▎
	//	footer: ▎
	BorderBarHeavy Border = "bar-heavy"

	// BorderBarLight.
	//
	//	header: │
	//	row:    │
	//	mid:    │
	//	footer: │
	BorderBarLight Border = "bar-light"

	// BorderArrow.
	//
	//	header: ▸─
	//	row:    │
	//	mid:    ├─
	//	footer: ▸─
	BorderArrow Border = "arrow"

	// BorderRoundedHeavy.
	//
	//	header: ╭━
	//	row:    ┃
	//	mid:    ┣━
	//	footer: ╰━
	BorderRoundedHeavy Border = "rounded-heavy"

	// BorderLightDouble.
	//
	//	header: ╒═
	//	row:    │
	//	mid:    ╞═
	//	footer: ╘═
	BorderLightDouble Border = "light-double"

	// BorderBoxDashed.
	//
	//	header: ┄┄
	//	row:    ┆
	//	mid:    ┄┄
	//	footer: ┄┄
	BorderBoxDashed Border = "box-dashed"

	// BorderBoxDotted.
	//
	//	header: ┈┈
	//	row:    │
	//	mid:    ┈┈
	//	footer: ┈┈
	BorderBoxDotted Border = "box-dottet"
)

var registry = map[Border]*FrameBorders{
	BorderDefault:       {"+ ", "| ", "+ ", "+ "},
	BorderRoundedCorner: {"╭─ ", "│  ", "├─ ", "╰─ "},
	BorderASCII:         {"+- ", "|  ", "+- ", "+- "},
	BorderDotted:        {".. ", ".  ", ".. ", ".. "},
	BorderMidDotted:     {"·· ", "·  ", "·· ", "·· "},
	BorderDouble:        {"╔═ ", "║  ", "╠═ ", "╚═ "},
	BorderSingle:        {"┌─ ", "│  ", "├─ ", "└─ "},
	BorderSimple:        {"- ", "| ", "- ", "- "},
	BorderBlockSmall:    {"▪ ", "│ ", "▪ ", "▪ "},
	BorderBlockSmall2:   {"▪ ", "| ", "▪ ", "▪ "},
	BorderDashed:        {"-- ", "|  ", "-- ", "-- "},
	BorderDashedRounded: {"╭╌ ", "┆  ", "├╌ ", "╰╌ "},
	BorderDoubleLeft:    {"╓─ ", "║  ", "╠─ ", "╙─ "},
	BorderHeavy:         {"┏━ ", "┃  ", "┣━ ", "┗━ "},
	BorderPlusSign:      {"+ ", "| ", "+ ", "+ "},

	BorderRoundedHeavy: {"╭━ ", "┃  ", "┣━ ", "╰━ "},
	BorderLightDouble:  {"╒═ ", "│  ", "╞═ ", "╘═ "},
	BorderBoxDashed:    {"┄┄ ", "┆  ", "┄┄ ", "┄┄ "},
	BorderBoxDotted:    {"┈┈ ", "┊  ", "┈┈ ", "┈┈ "},

	BorderComment: {"# ", "# ", "# ", "# "},
	BorderSlash:   {"// ", "// ", "// ", "// "},

	// no horizontal line, just the side
	BorderTree:     {"┌ ", "│ ", "├ ", "└ "},
	BorderBar:      {"┃ ", "┃ ", "┃ ", "┃ "},
	BorderBarLight: {"│ ", "│ ", "│ ", "│ "},
	BorderBarHeavy: {"▎ ", "▎ ", "▎ ", "▎ "},
	BorderArrow:    {"▸ ", "│ ", "▸ ", "▸ "},

	BorderDiamond:       {"◆─ ", "│  ", "├─ ", "◆─ "},
	BorderHollowDiamond: {"◇─ ", "│  ", "├─ ", "◇─ "},
	BorderCircle:        {"●─ ", "│  ", "├─ ", "●─ "},
	BorderChevron:       {"›─ ", "│  ", "├─ ", "›─ "},

	NoBorder: {"", "", "", ""},
}

func Borders() []string {
	keys := make([]string, 0, len(registry))
	for k := range registry {
		keys = append(keys, string(k))
	}
	slices.Sort(keys)
	return keys
}

func Lookup(border Border) (*FrameBorders, bool) {
	b, ok := registry[border]
	return b, ok
}

// Demo prints every registered border side by side, wrapping to new
// rows when the terminal is too narrow for another column.
func Demo(w io.Writer, width int, bold, dim func(string) string) {
	const gap = 3 // spaces between columns

	type cell struct {
		title string
		lines []string
		width int // widest visible line in the cell, title included
	}

	borders := Borders()
	cells := make([]cell, 0, len(borders))

	for _, name := range borders {
		var buf bytes.Buffer

		f := New(
			WithBorder(Border(name)),
			WithWriter(&buf),
		)

		f.Headerln("header").
			Rowln("row").
			Midln("mid").
			Footerln("footer").
			Flush()

		c := cell{
			title: bold(name),
			lines: strings.Split(strings.TrimRight(buf.String(), "\n"), "\n"),
			width: visibleWidth(name),
		}
		for _, l := range c.lines {
			c.width = max(c.width, visibleWidth(l))
		}

		cells = append(cells, c)
	}

	// add columns to the current row until the next one
	// would overflow. A row always has at least one column.
	for start := 0; start < len(cells); {
		end, used := start, 0
		for end < len(cells) {
			next := cells[end].width + gap
			if end > start && used+next > width {
				break
			}
			used += next
			end++
		}

		row := cells[start:end]

		// title line, then one line per frame line
		nlines := 0
		titles := make([]string, len(row))
		for i, c := range row {
			titles[i] = padRight(c.title, c.width+gap)
			nlines = max(nlines, len(c.lines))
		}
		fmt.Fprintln(w, strings.TrimRight(strings.Join(titles, ""), " "))

		for i := range nlines {
			var sb strings.Builder
			for _, c := range row {
				line := ""
				if i < len(c.lines) {
					line = c.lines[i]
				}
				sb.WriteString(padRight(line, c.width+gap))
			}
			fmt.Fprintln(w, strings.TrimRight(sb.String(), " "))
		}

		fmt.Fprintln(w) // blank line between rows of columns
		start = end
	}
}

func padRight(s string, n int) string {
	if pad := n - visibleWidth(s); pad > 0 {
		return s + strings.Repeat(" ", pad)
	}
	return s
}

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func visibleWidth(s string) int {
	return utf8.RuneCountInString(ansiEscapeRe.ReplaceAllString(s, ""))
}
