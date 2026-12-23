package pagetype

import "testing"

// shopRules are the page types of an invented shop: paginated variants told
// apart by path or by query string, and sub-requests that are not pages.
var shopRules = []Rule{
	{Name: "home", Path: `^/$`},
	{Name: "category_paged", Path: `^/[^/]+\.list/\d+/?$`},
	{Name: "category", Path: `^/[^/]+\.list$`},
	{Name: "product", Path: `^/[^/]+\.html$`},
	{Name: "brand_paged", Path: `^/brands/[^/]+/?$`, Query: `(^|&)page=`},
	{Name: "brand", Path: `^/brands(/|$)`},
	{Name: "blog", Path: `^/blog(/|$)`},
	{Name: "guide", Path: `^/buying-guides(/|$)`},
	{Name: "sitemap", Path: `^/sitemaps/`},
	{Name: "fragment", Path: `^/(items/(track|[^/]+/(price|more))|menu$|assets/)`},
}

func testClassify(t *testing.T, rules []Rule, cases map[string]string) {
	t.Helper()
	c, err := New(rules)
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range cases {
		if got := c.Classify(in); got != want {
			t.Errorf("Classify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassify(t *testing.T) {
	testClassify(t, shopRules, map[string]string{
		"https://www.example.com/":                              "home",
		"https://www.example.com":                               "home",
		"https://www.example.com/acme-mug-350ml.html":           "product",
		"https://www.example.com/acme-mug-350ml.html?ref=abc":   "product",
		"/mugs-and-cups.list":                                   "category",
		"/mugs-dishwasher-safe.list/4":                          "category_paged",
		"/mugs-dishwasher-safe.list/3/":                         "category_paged",
		"https://www.example.com/brands/acme":                   "brand",
		"https://www.example.com/brands/acme?page=13":           "brand_paged",
		"https://www.example.com/brands/acme?sort=x&page=2":     "brand_paged",
		"https://www.example.com/brands":                        "brand",
		"/blog/how-to-choose-a-mug/":                            "blog",
		"https://www.example.com/buying-guides/mugs/":           "guide",
		"/sitemaps/sitemap.xml.gz":                              "sitemap",
		"/items/track.json":                                     "fragment",
		"/items/acme-mug-350ml/price":                           "fragment",
		"/items/acme-mug-350ml/more.json":                       "fragment",
		"/items/acme-mug-350ml/reviews":                         Other,
		"/blogger":                                              Other,
		"/buying-guides.list":                                   "category",
		"/guides/mugs":                                          Other,
		"/brandsx":                                              Other,
		"/menu":                                                 "fragment",
		"/assets/123":                                           "fragment",
		"/cart":                                                 Other,
		"/menus":                                                Other,
		"https://www.example.com/category%20with%20spaces.list": "category",
	})
}

// The built-in rules only know paths that mean the same on any site.
func TestClassifyDefaults(t *testing.T) {
	testClassify(t, Defaults(), map[string]string{
		"https://www.example.com/":   "home",
		"https://www.example.com":    "home",
		"/blog":                      "blog",
		"/blog/how-to-choose-a-mug/": "blog",
		"/blogger":                   Other,
		"/brands/acme":               Other,
		"/acme-mug-350ml.html":       Other,
	})
}

func TestNewValidation(t *testing.T) {
	bad := [][]Rule{
		{{Name: "", Path: "^/"}},
		{{Name: Other, Path: "^/"}},
		{{Name: "a", Path: "^/"}, {Name: "a", Path: "^/x"}},
		{{Name: "a", Path: ""}},
		{{Name: "a", Path: "("}},
		{{Name: "a", Path: "^/", Query: "("}},
	}
	for i, rules := range bad {
		if _, err := New(rules); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

func TestNames(t *testing.T) {
	c, err := New([]Rule{{Name: "a", Path: "^/a"}, {Name: "b", Path: "^/b"}})
	if err != nil {
		t.Fatal(err)
	}
	got := c.Names()
	want := []string{"a", "b", Other}
	if len(got) != len(want) {
		t.Fatalf("Names() = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Names() = %v, want %v", got, want)
		}
	}
}
