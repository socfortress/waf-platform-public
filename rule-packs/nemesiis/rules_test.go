package nemesiis

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/corazawaf/coraza/v3"
)

// Run the generated pack without CRS so that only its own rules can satisfy a case.
func TestNemesIIS(t *testing.T) {
	const pathID = 9500000
	const componentID = 9500001
	const site = "iis.example.test"
	const markedPath = "/catalog/%E2%80%9Csample%E2%80%A8heading"
	const component = "/Windows/WinSxS/test_aspnet_webadmin_sample/notes.txt"

	for _, profile := range []struct{ mode, engine string }{
		{"observe", "On"}, {"block", "On"}, {"block", "DetectionOnly"},
	} {
		t.Run(profile.mode+"-"+profile.engine, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "rules")
			cmd := exec.Command("python3", "render.py", "--host", site, "--host", "legacy.example.test",
				"--mode", profile.mode, "--out", out)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("render: %v\n%s", err, output)
			}
			config := "SecRuleEngine " + profile.engine + "\n"
			for _, item := range []struct{ file, id string }{
				{"01-path-characters.conf", "9500000"}, {"02-webadmin-component.conf", "9500001"},
			} {
				raw, err := os.ReadFile(filepath.Join(out, item.file))
				if err != nil {
					t.Fatal(err)
				}
				if strings.Count(string(raw), "id:AUTO") != 1 {
					t.Fatalf("expected one platform ID in %s", item.file)
				}
				config += strings.Replace(string(raw), "id:AUTO", "id:"+item.id, 1)
			}
			waf, err := coraza.NewWAF(coraza.NewWAFConfig().WithDirectives(config))
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				name, host, method, uri string
				id                      int
			}{
				{"Unicode title with line separator", site, "GET", markedPath, pathID},
				{"ASCII quote with LF", site, "POST", "/titles/%22first%0Asecond", pathID},
				{"fullwidth quote with paragraph separator", site, "HEAD", "/titles/%EF%BC%82first%E2%80%A9second", pathID},
				{"right quote with NEL", site, "GET", "/titles/%E2%80%9Dfirst%C2%85second", pathID},
				{"second decode", site, "GET", "/titles/%2522first%250Dsecond", pathID},
				{"legacy notation in path", site, "GET", "/titles/%25U201Cfirst%25u2028second", pathID},
				{"encoded question mark in path", site, "GET", "/titles/%3Ffirst%22second%00end?q=ordinary", pathID},
				{"alias with case dot and port", "LEGACY.EXAMPLE.TEST.:8443", "GET", markedPath, pathID},
				{"unlisted subdomain", "a.iis.example.test", "GET", markedPath, 0},
				{"host suffix", "iis.example.test.other.test", "GET", markedPath, 0},
				{"punctuation and spaces", site, "GET", "/articles/%E2%80%9Chello%20world%E2%80%9D", 0},
				{"line separator alone", site, "GET", "/articles/first%E2%80%A8second", 0},
				{"query only", site, "GET", "/search?term=" + markedPath, 0},
				{"conditions split across path and query", site, "GET", "/articles/%22first?term=second%0Aline", 0},
				{"Web Forms page", site, "GET", "/Orders/Default.aspx?page=2", 0},
				{"component in path", site, "HEAD", component, componentID},
				{"encoded component in query", site, "GET", "/inventory?file=C%3A%5CWINDOWS%5Cwinsxs%5Ctest_aspnet_webadmin_sample%5Cnotes.txt", componentID},
				{"component on other site", "other.test", "GET", component, 0},
				{"component keyword alone", site, "GET", "/search?term=aspnet_webadmin", 0},
				{"component words in different query fields", site, "GET", "/search?q=/Windows/WinSxS/&name=aspnet_webadmin/sample", 0},
			} {
				t.Run(tc.name, func(t *testing.T) {
					tx := waf.NewTransaction()
					defer tx.Close()
					tx.ProcessURI(tc.uri, tc.method, "HTTP/1.1")
					tx.AddRequestHeader("Host", tc.host)
					it := tx.ProcessRequestHeaders()
					wantDeny := tc.id == pathID && profile.mode == "block" && profile.engine == "On"
					if (it != nil) != wantDeny || (it != nil && (it.Status != 403 || it.RuleID != tc.id)) {
						t.Fatalf("interruption %+v, want deny=%v from rule %d", it, wantDeny, tc.id)
					}
					var got, want []int
					for _, match := range tx.MatchedRules() {
						got = append(got, match.Rule().ID())
					}
					if tc.id != 0 {
						want = []int{tc.id}
					}
					if !slices.Equal(got, want) {
						t.Errorf("matched IDs %v, want %v", got, want)
					}
				})
			}
		})
	}
}
