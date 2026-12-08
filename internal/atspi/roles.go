package atspi

import "strings"

// roleNames maps the lowercase AT-SPI role names (underscores replaced by
// spaces) to their numeric role. The table follows atspi-constants.h; "button"
// is the alias for "push button" (ROLE_BUTTON).
var roleNames = map[string]uint32{
	"invalid":               0,
	"accelerator label":     1,
	"alert":                 2,
	"animation":             3,
	"arrow":                 4,
	"calendar":              5,
	"canvas":                6,
	"check box":             7,
	"check menu item":       8,
	"color chooser":         9,
	"column header":         10,
	"combo box":             11,
	"date editor":           12,
	"desktop icon":          13,
	"desktop frame":         14,
	"dial":                  15,
	"dialog":                16,
	"directory pane":        17,
	"drawing area":          18,
	"file chooser":          19,
	"filler":                20,
	"focus traversable":     21,
	"font chooser":          22,
	"frame":                 23,
	"glass pane":            24,
	"html container":        25,
	"icon":                  26,
	"image":                 27,
	"internal frame":        28,
	"label":                 29,
	"layered pane":          30,
	"list":                  31,
	"list item":             32,
	"menu":                  33,
	"menu bar":              34,
	"menu item":             35,
	"option pane":           36,
	"page tab":              37,
	"page tab list":         38,
	"panel":                 39,
	"password text":         40,
	"popup menu":            41,
	"progress bar":          42,
	"push button":           43,
	"button":                43,
	"radio button":          44,
	"radio menu item":       45,
	"root pane":             46,
	"row header":            47,
	"scroll bar":            48,
	"scroll pane":           49,
	"separator":             50,
	"slider":                51,
	"spin button":           52,
	"split pane":            53,
	"status bar":            54,
	"table":                 55,
	"table cell":            56,
	"table column header":   57,
	"table row header":      58,
	"tearoff menu item":     59,
	"terminal":              60,
	"text":                  61,
	"toggle button":         62,
	"tool bar":              63,
	"tool tip":              64,
	"tree":                  65,
	"tree table":            66,
	"unknown":               67,
	"viewport":              68,
	"window":                69,
	"extended":              70,
	"header":                71,
	"footer":                72,
	"paragraph":             73,
	"ruler":                 74,
	"application":           75,
	"autocomplete":          76,
	"editbar":               77,
	"embedded":              78,
	"entry":                 79,
	"chart":                 80,
	"caption":               81,
	"document frame":        82,
	"heading":               83,
	"page":                  84,
	"section":               85,
	"redundant object":      86,
	"form":                  87,
	"link":                  88,
	"input method window":   89,
	"table row":             90,
	"tree item":             91,
	"document spreadsheet":  92,
	"document presentation": 93,
	"document text":         94,
	"document web":          95,
	"document email":        96,
	"comment":               97,
	"list box":              98,
	"listbox":               98,
	"grouping":              99,
	"image map":             100,
	"notification":          101,
	"info bar":              102,
	"level bar":             103,
	"title bar":             104,
	"block quote":           105,
	"audio":                 106,
	"video":                 107,
	"definition":            108,
	"article":               109,
	"landmark":              110,
	"log":                   111,
	"marquee":               112,
	"math":                  113,
	"rating":                114,
	"timer":                 115,
	"static":                116,
	"math fraction":         117,
	"math root":             118,
	"subscript":             119,
	"superscript":           120,
	"description list":      121,
	"description term":      122,
	"description value":     123,
	"footnote":              124,
	"content deletion":      125,
	"content insertion":     126,
	"mark":                  127,
	"suggestion":            128,
	"push button menu":      129,
	"switch":                130,
}

// RoleByName resolves a lowercase AT-SPI role name to its numeric role.
func RoleByName(name string) (uint32, bool) {
	v, ok := roleNames[strings.ToLower(strings.TrimSpace(name))]
	return v, ok
}

// roleByNumber maps a numeric role to its canonical name. Aliases are skipped.
var roleByNumber = func() map[uint32]string {
	m := make(map[uint32]string, len(roleNames))
	for name, num := range roleNames {
		if name == "button" || name == "listbox" {
			continue
		}
		m[num] = name
	}
	return m
}()

// RoleName returns the canonical name for a numeric role.
func RoleName(num uint32) (string, bool) {
	n, ok := roleByNumber[num]
	return n, ok
}
