package citeproc_test

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/locales"
)

// TestSequentialCiteMatchesBatchDeterministically verifies that sequential Cite
// and CiteCluster calls produce output identical to batch SetClusters across all
// bundled golden styles plus synthetic styles covering note-class disambiguation,
// given-name-with-initials, add-names rollback, and year-suffix collapsing.
// Each seeded random document is run 3x sequentially to assert determinism, and
// Citations()/Bibliography() are also called mid-sequence to verify no stale state.
func TestSequentialCiteMatchesBatchDeterministically(t *testing.T) {
	allLocales, err := locales.All()
	if err != nil {
		t.Fatalf("locales.All: %v", err)
	}

	type styleCase struct {
		name  string
		style *citeproc.Style
	}
	var styles []styleCase

	goldenPaths, err := filepath.Glob(filepath.Join("testdata", "golden", "styles", "*.csl"))
	if err != nil || len(goldenPaths) == 0 {
		t.Fatalf("glob golden styles: %v (found %d)", err, len(goldenPaths))
	}
	for _, p := range goldenPaths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		st, err := citeproc.ParseStyle(data)
		if err != nil {
			t.Fatalf("ParseStyle(%s): %v", p, err)
		}
		styles = append(styles, styleCase{
			name:  strings.TrimSuffix(filepath.Base(p), ".csl"),
			style: st,
		})
	}

	// Synthetic styles covering note-class <if disambiguate="true">, primary-name-with-initials
	// with et-al-min=2 (GB/T author-date pattern), and all-names + add-names (MLA pattern).
	synthetic := []struct {
		name string
		xml  string
	}{
		{
			name: "synthetic-note-disambiguate",
			xml: `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="note" version="1.0" default-locale="en-GB">
  <info><title>Note Disamb</title><id>note-disamb</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation disambiguate-add-givenname="true" disambiguate-add-names="true">
    <layout suffix="." delimiter="; ">
      <choose>
        <if position="ibid-with-locator"><text term="ibid"/><text variable="locator" prefix=" "/></if>
        <else-if position="ibid"><text term="ibid"/></else-if>
        <else-if position="subsequent">
          <names variable="author"><name form="short" and="text" et-al-min="3" et-al-use-first="1"/></names>
          <choose><if disambiguate="true"><text variable="title" prefix=", " quotes="true"/></if></choose>
          <text variable="first-reference-note-number" prefix=" (n " suffix=")"/>
        </else-if>
        <else>
          <names variable="author"><name and="text" et-al-min="3" et-al-use-first="1"/></names>
          <text variable="title" prefix=", " quotes="true"/>
          <date variable="issued" prefix=" (" suffix=")"><date-part name="year"/></date>
        </else>
      </choose>
    </layout>
  </citation>
  <bibliography>
    <sort><key variable="author"/><key variable="title"/></sort>
    <layout suffix=".">
      <names variable="author" suffix=", "><name name-as-sort-order="all" and="text"/></names>
      <text variable="title" quotes="true"/>
      <date variable="issued" prefix=" (" suffix=")"><date-part name="year"/></date>
    </layout>
  </bibliography>
</style>`,
		},
		{
			name: "synthetic-gbt-author-date",
			xml: `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="zh-CN">
  <info><title>GBT AD</title><id>gbt-ad</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation et-al-min="2" et-al-use-first="1" disambiguate-add-year-suffix="true" disambiguate-add-names="true" disambiguate-add-givenname="true" givenname-disambiguation-rule="primary-name-with-initials" collapse="year">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author"><name form="short" initialize-with=" " name-as-sort-order="all" sort-separator=" "/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
  <bibliography>
    <sort><key variable="author"/><key variable="issued"/><key variable="title"/></sort>
    <layout suffix=".">
      <group delimiter=", ">
        <names variable="author"><name name-as-sort-order="all" initialize-with=" " sort-separator=" "/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
      <text variable="title" prefix=". "/>
    </layout>
  </bibliography>
</style>`,
		},
		{
			name: "synthetic-mla-add-names",
			xml: `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>MLA</title><id>mla</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation et-al-min="3" et-al-use-first="1" disambiguate-add-names="true" disambiguate-add-givenname="true">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author"><name form="short" and="text" delimiter=", "/></names>
        <choose><if disambiguate="true"><text variable="title" quotes="true"/></if></choose>
      </group>
    </layout>
  </citation>
  <bibliography subsequent-author-substitute="———">
    <sort><key variable="author"/><key variable="title"/></sort>
    <layout suffix=".">
      <names variable="author" suffix=". "><name name-as-sort-order="first" and="text" delimiter=", " et-al-min="3" et-al-use-first="1"/></names>
      <text variable="title" quotes="true"/>
    </layout>
  </bibliography>
</style>`,
		},
	}
	for _, s := range synthetic {
		st, err := citeproc.ParseStyle([]byte(s.xml))
		if err != nil {
			t.Fatalf("ParseStyle(%s): %v", s.name, err)
		}
		styles = append(styles, styleCase{name: s.name, style: st})
	}

	fams := []string{"Smith", "Doe", "Roe"}
	givs := []string{"John", "Jane", "James", "Al"}
	const trialsPerStyle = 80

	for _, sc := range styles {
		t.Run(sc.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(42))
			for trial := 0; trial < trialsPerStyle; trial++ {
				n := 2 + rng.Intn(6)
				var sb strings.Builder
				sb.WriteByte('[')
				for i := 0; i < n; i++ {
					if i > 0 {
						sb.WriteByte(',')
					}
					na := 1 + rng.Intn(3)
					au := make([]string, na)
					for k := 0; k < na; k++ {
						au[k] = fmt.Sprintf(`{"family":%q,"given":%q}`, fams[rng.Intn(len(fams))], givs[rng.Intn(len(givs))])
					}
					fmt.Fprintf(&sb,
						`{"id":"i%d","type":"article-journal","title":"Title %c%d","container-title":"J","volume":"%d","page":"1-2","author":[%s],"issued":{"date-parts":[[%d]]}}`,
						i, 'A'+rune(rng.Intn(26)), i, i+1, strings.Join(au, ","), 2020+rng.Intn(2),
					)
				}
				sb.WriteByte(']')
				items, err := citeproc.ParseItems([]byte(sb.String()))
				if err != nil {
					t.Fatalf("trial %d ParseItems: %v", trial, err)
				}

				nc := 1 + rng.Intn(6)
				clusters := make([]citeproc.Cluster, nc)
				for c := 0; c < nc; c++ {
					cl := citeproc.Cluster{NoteIndex: c + 1}
					k := 1 + rng.Intn(3)
					seen := make(map[int]bool, k)
					for j := 0; j < k; j++ {
						x := rng.Intn(n)
						if seen[x] {
							continue
						}
						seen[x] = true
						ci := citeproc.CiteItem{ID: fmt.Sprintf("i%d", x)}
						if rng.Intn(6) == 0 {
							ci.Locator = fmt.Sprintf("%d", 10+rng.Intn(50))
							ci.LocatorType = citeproc.NormalizeLocator("page")
						}
						if rng.Intn(10) == 0 {
							ci.SuppressAuthor = true
						}
						cl.Items = append(cl.Items, ci)
					}
					clusters[c] = cl
				}

				renderDoc := func(mode string) string {
					p := citeproc.NewProcessor(sc.style, citeproc.WithLocales(allLocales...))
					p.AddItems(items...)
					switch mode {
					case "seq":
						for _, cl := range clusters {
							if _, err := p.Cite(cl); err != nil {
								t.Fatalf("trial %d Cite: %v", trial, err)
							}
						}
					case "seq-interleaved":
						mid := len(clusters) / 2
						for i, cl := range clusters {
							if _, err := p.Cite(cl); err != nil {
								t.Fatalf("trial %d Cite: %v", trial, err)
							}
							if i == mid {
								if _, err := p.Citations(); err != nil {
									t.Fatalf("trial %d mid Citations: %v", trial, err)
								}
								if _, err := p.Bibliography(); err != nil {
									t.Fatalf("trial %d mid Bibliography: %v", trial, err)
								}
							}
						}
					case "seq-cluster":
						for _, cl := range clusters {
							if _, err := p.CiteCluster(cl); err != nil {
								t.Fatalf("trial %d CiteCluster: %v", trial, err)
							}
						}
					case "batch":
						if _, err := p.SetClusters(clusters); err != nil {
							t.Fatalf("trial %d SetClusters: %v", trial, err)
						}
					}
					cs, err := p.Citations()
					if err != nil {
						t.Fatalf("trial %d Citations(%s): %v", trial, mode, err)
					}
					bib, err := p.Bibliography()
					if err != nil {
						t.Fatalf("trial %d Bibliography(%s): %v", trial, mode, err)
					}
					var out strings.Builder
					for i, c := range cs {
						fmt.Fprintf(&out, "[%d] %s || %s\n", i, c.Plain(), c.HTML())
					}
					out.WriteString("--BIB--\n")
					out.WriteString(bib.Plain())
					out.WriteString("\n--BIB-HTML--\n")
					out.WriteString(bib.HTML())
					return out.String()
				}

				batchOut := renderDoc("batch")
				for run := 0; run < 3; run++ {
					seqOut := renderDoc("seq")
					if seqOut != batchOut {
						t.Fatalf("style=%s trial=%d run=%d: sequential Cite != batch SetClusters\nitems=%s\nclusters=%+v\n--- SEQ ---\n%s\n--- BATCH ---\n%s",
							sc.name, trial, run, sb.String(), clusters, seqOut, batchOut)
					}
				}
				if got := renderDoc("seq-cluster"); got != batchOut {
					t.Fatalf("style=%s trial=%d: sequential CiteCluster != batch SetClusters\n--- SEQ-CLUSTER ---\n%s\n--- BATCH ---\n%s",
						sc.name, trial, got, batchOut)
				}
				if got := renderDoc("seq-interleaved"); got != batchOut {
					t.Fatalf("style=%s trial=%d: interleaved Citations/Bibliography reused stale state\n--- INTERLEAVED ---\n%s\n--- BATCH ---\n%s",
						sc.name, trial, got, batchOut)
				}
			}
		})
	}
}
