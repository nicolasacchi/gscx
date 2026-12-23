package commands

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicolasacchi/clicore/cierrors"
	"github.com/nicolasacchi/gscx/internal/config"
	"github.com/nicolasacchi/gscx/internal/output"
	"github.com/nicolasacchi/gscx/internal/pagetype"
)

// shopConfig is the config file of an invented shop: the site, its page types
// (product, category, brand, …) and everything else that has no default.
const shopConfig = "../config/testdata/shop.toml"

func testConfig(t *testing.T) config.Config {
	t.Helper()
	c, err := config.Load(shopConfig)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func testClassifier(t *testing.T) *pagetype.Classifier {
	t.Helper()
	c, err := pagetype.New(testConfig(t).PageTypes)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// wantConfigError checks that err is a validation error (exit code 3) whose
// hint names every way to set the missing value.
func wantConfigError(t *testing.T, err error, names ...string) {
	t.Helper()
	var ae *cierrors.APIError
	if !errors.As(err, &ae) || ae.Kind != "validation" || ae.ExitCode() != 3 {
		t.Fatalf("err = %v, want a validation error", err)
	}
	for _, n := range names {
		if !strings.Contains(ae.Hint, n) {
			t.Errorf("hint %q does not name %s", ae.Hint, n)
		}
	}
}

func TestExplicitLimitZeroMeansUnlimited(t *testing.T) {
	old := flagLimit
	t.Cleanup(func() {
		flagLimit = old
		// cobra keeps Changed across Execute calls on the shared rootCmd.
		rootCmd.PersistentFlags().Lookup("limit").Changed = false
		rootCmd.SetArgs(nil)
	})
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetArgs([]string{"config", "path", "--limit", "0", "--config", t.TempDir() + "/c.toml"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if flagLimit != output.Unlimited {
		t.Fatalf("flagLimit = %d, want %d", flagLimit, output.Unlimited)
	}
}

// Nothing that describes a website has a default: every command that needs the
// value must fail, before any request, naming the ways to set it.
func TestMissingConfig(t *testing.T) {
	for _, env := range []string{"GSCX_SITE", "DD_API_KEY", "DD_APP_KEY"} {
		t.Setenv(env, "")
	}
	t.Setenv("GSCX_CRUX_API_KEY", cwvTestKey)
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	none := filepath.Join(dir, "none.toml")
	initialized := write("init.toml", "site = \"\"\nsitemaps = []\n[datadog]\nquery = \"\"\n") // as left by config init
	queryOnly := write("query.toml", "[datadog]\nquery = \"service:web\"\n")

	site := []string{"site", "--site", "GSCX_SITE"}
	sitemaps := []string{"sitemaps", "--sitemap"}
	ddQuery := []string{"[datadog] query"}
	cases := []struct {
		config string
		args   []string
		names  []string
	}{
		{none, []string{"sites", "get"}, site},
		{initialized, []string{"sites", "get"}, site},
		{none, []string{"analytics", "query"}, site},
		{none, []string{"analytics", "quick-wins"}, site},
		{none, []string{"pages", "trend"}, site},
		{none, []string{"sitemaps", "list"}, site},
		{none, []string{"sitemaps", "get", "https://www.example.com/sitemap.xml"}, site},
		{none, []string{"sitemaps", "audit"}, site},
		{none, []string{"inspect", "https://www.example.com/"}, site},
		{none, []string{"inspect", "batch"}, site},
		{none, []string{"coverage"}, site},
		{none, []string{"coverage", "urls"}, site},
		{none, []string{"rich"}, site},
		{none, []string{"rich", "urls", "--rich-type", "Breadcrumbs"}, site},
		{none, []string{"cwv", "--sample", "1"}, site},
		{queryOnly, []string{"crawl", "--with-coverage"}, site},

		{none, []string{"inspect", "batch", "--site", testSite}, sitemaps},
		{initialized, []string{"inspect", "batch", "--site", testSite}, sitemaps},
		{none, []string{"coverage", "--frame", "--site", testSite}, sitemaps},
		{none, []string{"rich", "--frame", "--site", testSite}, sitemaps},
		{none, []string{"cwv", "--sample", "1", "--from-sitemaps", "--site", testSite}, sitemaps},

		{none, []string{"crawl"}, ddQuery},
		{initialized, []string{"crawl"}, ddQuery},
		{none, []string{"crawl", "history"}, ddQuery},
		{none, []string{"crawl", "paths", "--type", "blog"}, ddQuery},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " ")+" "+filepath.Base(tc.config), func(t *testing.T) {
			_, err := runCLI(t, append(tc.args, "--config", tc.config, "--db", filepath.Join(dir, "gscx.db"))...)
			wantConfigError(t, err, tc.names...)
		})
	}
}

func TestSiteFromEnvironment(t *testing.T) {
	dir := t.TempDir()
	base := []string{"coverage", "--config", filepath.Join(dir, "none.toml"), "--db", filepath.Join(dir, "gscx.db")}
	t.Setenv("GSCX_SITE", testSite)
	out, err := runCLI(t, base...)
	if err != nil || !strings.Contains(out, testSite) {
		t.Errorf("GSCX_SITE alone must be enough: %v\n%s", err, out)
	}
}

func TestDoctorReportsMissingConfig(t *testing.T) {
	old := cfg
	t.Cleanup(func() { cfg = old })
	cfg = config.Defaults()
	t.Setenv("GSCX_SITE", "")
	t.Setenv("DD_API_KEY", "k1")
	t.Setenv("DD_APP_KEY", "k2")

	if c := checkSearchConsole(context.Background()); c.OK || !strings.Contains(c.Hint, "GSCX_SITE") {
		t.Errorf("search_console = %+v, want a failure that says how to set the site", c)
	}
	// Datadog is optional: keys without a log query are not a failure.
	if c := checkDatadog(context.Background()); !c.OK || !strings.Contains(c.Detail, "no log query") || !strings.Contains(c.Hint, "[datadog] query") {
		t.Errorf("datadog = %+v", c)
	}
}
