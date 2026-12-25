package catalog

// Font is a free font on offer for the game, released on GitHub as a single file.
type Font struct {
	ID     string
	Name   Text
	GitHub string
	Asset  string // A pattern for the whole file name.
}

// Fonts are drawn for Chinese and have Latin letters too. A preview of each is in the look package.
var Fonts = []Font{
	{"wenkai", Text{"en": "LXGW WenKai", "zh-Hans": "霞鹜文楷"}, "lxgw/LxgwWenKai", `^LXGWWenKai-Medium\.ttf$`},
	{"neoxihei", Text{"en": "LXGW Neo XiHei", "zh-Hans": "霞鹜新晰黑"}, "lxgw/LxgwNeoXiHei", `^LXGWNeoXiHei\.ttf$`},
	{"zhenkai", Text{"en": "LXGW ZhenKai", "zh-Hans": "霞鹜臻楷"}, "lxgw/LxgwZhenKai", `^LXGWZhenKaiSlabGB-Regular\.ttf$`},
	{"yozai", Text{"en": "Yozai", "zh-Hans": "悠哉字体"}, "lxgw/yozai-font", `^Yozai-Medium\.ttf$`},
	{"xiaolai", Text{"en": "Xiaolai", "zh-Hans": "小赖字体"}, "lxgw/kose-font", `^Xiaolai-Regular\.ttf$`},
}
