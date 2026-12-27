package desktop

import "strings"

// colors are those of the page, see web/style.css.
type colors struct {
	card, paper, ink, soft, line, shade, blue, fill, tint, bad, wrong, red uint32
	level                                                                  [3]uint32 // plain, care, danger
}

var (
	light = colors{0xffffff, 0xfff8f2, 0x13233b, 0x5d6e85, 0x16161d, 0x16161d, 0x2d5fe8, 0x2d5fe8, 0xe9eefd, 0xc03325, 0xfdeae7, 0xd63b2d, [3]uint32{0x1a8a5c, 0xb87400, 0xd63b2d}}
	dark  = colors{0x182238, 0x0f1728, 0xeef1f7, 0x9fadc4, 0x56668a, 0x060a13, 0x7ea0ff, 0x4470f0, 0x223056, 0xff8f83, 0x3c1f20, 0xc8402f, [3]uint32{0x1c8f60, 0xa86a00, 0xc8402f}}
)

// smallW is how wide the small window is.
const smallW = 380

// clean takes out what would end a text early.
func clean(s string) string { return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "\uFFFD") }
