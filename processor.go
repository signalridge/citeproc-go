package citeproc

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/signalridge/citeproc-go/csl"
)

// Type aliases re-exported from package csl for a compact, ergonomic root API.
type (
	// Style is a parsed CSL 1.0.2 style document. Immutable after parsing and safe
	// for concurrent reuse across multiple goroutines and Processors.
	Style = csl.Style
	// Locale is a parsed CSL 1.0.2 locale document. Immutable after parsing and safe
	// for concurrent reuse across multiple goroutines and Processors.
	Locale = csl.Locale
	// Item is a CSL-JSON bibliographic item.
	Item = csl.Item
	// Name is a CSL-JSON personal or institutional name.
	Name = csl.Name
	// DateValue is a CSL-JSON date or date range.
	DateValue = csl.DateValue
	// LocatorType identifies a CSL citation locator type (such as page or chapter).
	LocatorType = csl.Locator
)

// ParseStyle parses a CSL 1.0.2 XML style document.
func ParseStyle(data []byte) (*Style, error) {
	return csl.ParseStyle(data)
}

// ParseStyleStrict parses a CSL 1.0.2 XML style document and returns an error
// on unknown enum attribute values such as invalid display="..." values.
func ParseStyleStrict(data []byte) (*Style, error) {
	return csl.ParseStyleStrict(data)
}

// LoadStyle reads and parses a CSL 1.0.2 style from an fs.FS (such as an embed.FS).
func LoadStyle(fsys fs.FS, name string) (*Style, error) {
	if fsys == nil {
		return nil, fmt.Errorf("citeproc: load style %q: nil fs.FS", name)
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("citeproc: load style %q: %w", name, err)
	}
	return csl.ParseStyle(data)
}

// ParseLocale parses a CSL 1.0.2 XML locale document.
func ParseLocale(data []byte) (*Locale, error) {
	return csl.ParseLocale(data)
}

// LoadLocale reads and parses a single CSL locale XML file from an fs.FS.
func LoadLocale(fsys fs.FS, name string) (*Locale, error) {
	if fsys == nil {
		return nil, fmt.Errorf("citeproc: load locale %q: nil fs.FS", name)
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("citeproc: load locale %q: %w", name, err)
	}
	return csl.ParseLocale(data)
}

// LoadLocales reads and parses all locales-*.xml files from an fs.FS.
func LoadLocales(fsys fs.FS) ([]*Locale, error) {
	if fsys == nil {
		return nil, fmt.Errorf("citeproc: read locales dir: nil fs.FS")
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("citeproc: read locales dir: %w", err)
	}
	var out []*Locale
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "locales-") || !strings.HasSuffix(e.Name(), ".xml") {
			continue
		}
		loc, err := LoadLocale(fsys, e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, loc)
	}
	return out, nil
}

// ParseItems parses a CSL-JSON array of bibliographic items (or a single CSL-JSON object).
func ParseItems(data []byte) ([]Item, error) {
	return csl.ParseItems(data)
}

// NormalizeLocator canonicalizes CSL locator names (such as "page" or legacy
// "sub verbo") to a LocatorType.
func NormalizeLocator(s string) LocatorType {
	return csl.NormalizeLocator(s)
}

// CiteItem references one bibliographic item within a citation Cluster,
// optionally with a locator, prefix, suffix, or author-suppression flags.
type CiteItem struct {
	ID             string
	Locator        string
	LocatorType    LocatorType
	Prefix         string
	Suffix         string
	SuppressAuthor bool
	AuthorOnly     bool
}

// Cluster represents a single in-text citation or footnote cluster containing one or more CiteItems.
type Cluster struct {
	ID        string
	Items     []CiteItem
	NoteIndex int
}

// CiteItemOutput is the individually rendered citation for a single CiteItem in a Cluster,
// produced with the cluster's full document-wide disambiguation, numbering, and position state.
type CiteItemOutput struct {
	ID       string
	Rendered Rendered
}

// ClusterOutput holds both the combined rendered citation for a Cluster and the
// per-item rendered citations in cluster order.
type ClusterOutput struct {
	Rendered Rendered
	Items    []CiteItemOutput
}

// StringCollator compares two non-numeric sort text fragments under a BCP 47
// locale tag, returning < 0 if a < b, 0 if a == b, or > 0 if a > b.
type StringCollator func(locale, a, b string) int

// Option configures a Processor.
type Option func(*Processor)

// WithCollator configures a custom locale-aware string collator (for example,
// golang.org/x/text/collate for Chinese pinyin/stroke or Swedish collation)
// while keeping citeproc-go free of external dependencies.
func WithCollator(c StringCollator) Option {
	return func(p *Processor) {
		p.collator = c
	}
}

// WithLocales registers external CSL locales with the Processor. Nil entries are ignored.
func WithLocales(locs ...*Locale) Option {
	return func(p *Processor) {
		for _, l := range locs {
			if l != nil {
				p.locales = append(p.locales, l)
			}
		}
	}
}

// WithLocaleFS loads all locales-*.xml files from fsys into the Processor.
func WithLocaleFS(fsys fs.FS) Option {
	return func(p *Processor) {
		if fsys == nil {
			p.initErr = fmt.Errorf("citeproc: nil locale fs.FS")
			return
		}
		if locs, err := LoadLocales(fsys); err == nil {
			p.locales = append(p.locales, locs...)
		} else {
			p.initErr = err
		}
	}
}

// WithDefaultLocale overrides the style's default-locale language code (e.g., "zh-CN", "en-GB").
func WithDefaultLocale(lang string) Option {
	return func(p *Processor) {
		p.overrideLang = lang
	}
}

// WithCJKFullShortName controls whether CJK (Chinese/Japanese/Korean) personal
// names keep their given name under form="short".
//
// By default (false), CJK names under form="short" render only the family name
// (matching citeproc-js and Japanese citation convention, e.g. "(村上, 1987)").
// Pass WithCJKFullShortName(true) to preserve full CJK names in short citations
// (e.g. "(张伟, 2024)").
func WithCJKFullShortName(enabled bool) Option {
	return func(p *Processor) {
		p.cjkFullShortName = enabled
	}
}

// Processor formats citations and bibliographies according to a CSL 1.0.2 style.
//
// Concurrency: a Processor holds mutable citation/item state and is NOT safe for
// concurrent use from multiple goroutines without external synchronization.
// Create a separate Processor per concurrent formatting operation; the underlying
// *Style and []*Locale values may be shared freely across Processors.
type Processor struct {
	style            *Style
	locales          []*Locale
	overrideLang     string
	collator         StringCollator
	cjkFullShortName bool
	initErr          error

	itemsByID    map[string]*Item
	itemOrder    []string
	uncitedOrder []string
	uncitedSet   map[string]bool
	clusters     []Cluster

	citationModeExplicit bool
	nextAutoClusterID    int
	prevClusterHTML      map[string]string
	prevClusterSig       map[string]string
	prevClusterOrder     []string
	prevBibHTML          string
	hasPrevBib           bool

	dirty       bool
	sc          *styleContext
	bibKeyCache map[string][]sortValue
	citKeyCache map[string][]sortValue
	engine      *engine
}

// NewProcessor creates a new CSL 1.0.2 Processor for the given Style.
func NewProcessor(style *Style, opts ...Option) *Processor {
	p := &Processor{
		style:     style,
		itemsByID: make(map[string]*Item),
		dirty:     true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(p)
		}
	}
	return p
}

// EffectiveLocale returns the resolved BCP 47 locale tag that this Processor
// uses for formatting (WithDefaultLocale override, else the style's
// default-locale, else "en-US").
func (p *Processor) EffectiveLocale() string {
	return resolveEffectiveLocale(p.style, p.overrideLang)
}

// AddItems registers one or more CSL-JSON items in the processor catalog.
// Items with an existing ID replace the previous entry while preserving insertion order.
func (p *Processor) AddItems(items ...Item) {
	for i := range items {
		cp := items[i]
		if _, exists := p.itemsByID[cp.ID]; !exists {
			p.itemOrder = append(p.itemOrder, cp.ID)
		}
		p.itemsByID[cp.ID] = &cp
		delete(p.bibKeyCache, cp.ID)
		delete(p.citKeyCache, cp.ID)
	}
	p.dirty = true
}

// RemoveItems removes one or more bibliographic items from the processor catalog
// by ID and invalidates cached resolution state.
func (p *Processor) RemoveItems(ids ...string) {
	if len(ids) == 0 {
		return
	}
	removed := false
	delSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		if _, exists := p.itemsByID[id]; exists {
			delete(p.itemsByID, id)
			delete(p.bibKeyCache, id)
			delete(p.citKeyCache, id)
			delSet[id] = true
			removed = true
		}
	}
	if !removed {
		return
	}
	kept := p.itemOrder[:0]
	for _, id := range p.itemOrder {
		if !delSet[id] {
			kept = append(kept, id)
		}
	}
	p.itemOrder = kept
	p.dirty = true
}

// AddUncitedItems registers one or more item IDs to include in the bibliography
// even when they are not cited in any cluster (similar to LaTeX \nocite).
// Duplicate or empty IDs are ignored while preserving insertion order.
// Unknown IDs not present in the catalog at formatting time are skipped.
func (p *Processor) AddUncitedItems(ids ...string) {
	if len(ids) == 0 {
		return
	}
	if p.uncitedSet == nil {
		p.uncitedSet = make(map[string]bool, len(ids))
	}
	changed := false
	for _, id := range ids {
		if id == "" || p.uncitedSet[id] {
			continue
		}
		p.uncitedSet[id] = true
		p.uncitedOrder = append(p.uncitedOrder, id)
		changed = true
	}
	if changed {
		p.dirty = true
	}
}

// SetUncitedItems replaces the list of uncited item IDs included in the
// bibliography. Calling SetUncitedItems with no arguments clears all uncited items.
func (p *Processor) SetUncitedItems(ids ...string) {
	p.uncitedOrder = nil
	p.uncitedSet = nil
	if len(ids) > 0 {
		p.uncitedSet = make(map[string]bool, len(ids))
		p.uncitedOrder = make([]string, 0, len(ids))
		for _, id := range ids {
			if id == "" || p.uncitedSet[id] {
				continue
			}
			p.uncitedSet[id] = true
			p.uncitedOrder = append(p.uncitedOrder, id)
		}
	}
	p.dirty = true
}

// Cite appends cluster to the document, resolves document-wide disambiguation,
// positions, and collapsing, and returns the Rendered citation for this cluster.
//
// If later clusters change disambiguation or numbering for earlier citations,
// call Citations() to retrieve all clusters rendered with the final document state.
func (p *Processor) Cite(cluster Cluster) (Rendered, error) {
	idx, err := p.appendCluster(cluster)
	if err != nil {
		return Rendered{}, err
	}
	return p.engine.buildClusterOutput(idx), nil
}

// CiteCluster appends cluster to the document, resolves document-wide
// disambiguation, positions, and collapsing, and returns both the combined
// cluster Rendered output and per-item Rendered outputs in cluster order
// without mutating position/ibid state across items.
func (p *Processor) CiteCluster(cluster Cluster) (ClusterOutput, error) {
	idx, err := p.appendCluster(cluster)
	if err != nil {
		return ClusterOutput{}, err
	}
	return p.engine.buildClusterWithItems(idx), nil
}

func (p *Processor) appendCluster(cluster Cluster) (int, error) {
	if p.initErr != nil {
		return -1, p.initErr
	}
	if p.style == nil {
		return -1, fmt.Errorf("citeproc: nil style")
	}
	if p.style.Citation == nil || p.style.Citation.Layout == nil {
		return -1, fmt.Errorf("citeproc: style has no <citation><layout>")
	}
	if err := p.validateClusterItems(cluster); err != nil {
		return -1, err
	}
	cp := cluster
	if len(cluster.Items) > 0 {
		cp.Items = make([]CiteItem, len(cluster.Items))
		copy(cp.Items, cluster.Items)
	}
	prevLen := len(p.clusters)
	prevExplicit := p.citationModeExplicit
	p.clusters = append(p.clusters, cp)
	p.citationModeExplicit = true

	if !p.dirty && p.engine != nil && p.engine.err == nil && p.engine.explicitCitations {
		if !p.engine.appendClusterIncremental(cp) {
			p.dirty = true
			p.ensureResolved()
		}
	} else {
		p.dirty = true
		p.ensureResolved()
	}

	if p.engine.err != nil {
		err := p.engine.err
		p.clusters = p.clusters[:prevLen]
		p.citationModeExplicit = prevExplicit
		p.dirty = true
		p.engine = nil
		return -1, err
	}
	return len(p.clusters) - 1, nil
}

func (p *Processor) validateClusterItems(cluster Cluster) error {
	for _, ci := range cluster.Items {
		if _, ok := p.itemsByID[ci.ID]; !ok {
			return fmt.Errorf("%w: %q", ErrUnknownItem, ci.ID)
		}
	}
	return nil
}

// Citations returns all cited clusters rendered with complete document-wide
// disambiguation, citation numbering, positions, and collapsing.
func (p *Processor) Citations() ([]Rendered, error) {
	if p.initErr != nil {
		return nil, p.initErr
	}
	if p.style == nil {
		return nil, fmt.Errorf("citeproc: nil style")
	}
	if p.style.Citation == nil || p.style.Citation.Layout == nil {
		return nil, fmt.Errorf("citeproc: style has no <citation><layout>")
	}
	p.ensureResolved()
	if p.engine.err != nil {
		return nil, p.engine.err
	}
	out := make([]Rendered, len(p.clusters))
	for i := range p.clusters {
		out[i] = p.engine.buildClusterOutput(i)
	}
	return out, nil
}

// CitationClusters returns all cited clusters with both combined and per-item
// Rendered outputs using the final document-wide disambiguation, numbering,
// positions, and collapsing state.
func (p *Processor) CitationClusters() ([]ClusterOutput, error) {
	if p.initErr != nil {
		return nil, p.initErr
	}
	if p.style == nil {
		return nil, fmt.Errorf("citeproc: nil style")
	}
	if p.style.Citation == nil || p.style.Citation.Layout == nil {
		return nil, fmt.Errorf("citeproc: style has no <citation><layout>")
	}
	p.ensureResolved()
	if p.engine.err != nil {
		return nil, p.engine.err
	}
	out := make([]ClusterOutput, len(p.clusters))
	for i := range p.clusters {
		out[i] = p.engine.buildClusterWithItems(i)
	}
	return out, nil
}

// Bibliography returns the sorted, disambiguated bibliography for all cited and
// uncited items (or all added items if neither Cite nor AddUncitedItems has been
// called). If the style defines no <bibliography><layout>, Bibliography returns
// an empty Bibliography with a nil error.
func (p *Processor) Bibliography() (Bibliography, error) {
	if p.initErr != nil {
		return Bibliography{}, p.initErr
	}
	if p.style == nil {
		return Bibliography{}, fmt.Errorf("citeproc: nil style")
	}
	if p.style.Bibliography == nil || p.style.Bibliography.Layout == nil {
		return Bibliography{}, nil
	}
	p.ensureResolved()
	if p.engine.err != nil {
		return Bibliography{}, p.engine.err
	}
	bib := p.engine.buildBibliography()
	if p.engine.err != nil {
		return Bibliography{}, p.engine.err
	}
	return bib, nil
}

// ResetClusters clears all recorded citation clusters and document diff snapshots
// while keeping added items, style, and locales intact.
func (p *Processor) ResetClusters() {
	p.clusters = nil
	p.citationModeExplicit = false
	p.prevClusterHTML = nil
	p.prevClusterSig = nil
	p.prevClusterOrder = nil
	p.prevBibHTML = ""
	p.hasPrevBib = false
	p.dirty = true
	p.engine = nil
}

func (p *Processor) ensureResolved() {
	if !p.dirty && p.engine != nil {
		return
	}
	if p.sc == nil {
		sc := newStyleContext(p.style, p.locales, p.overrideLang, p.collator)
		sc.cjkFullShortName = p.cjkFullShortName
		p.sc = sc
	}
	eng := newEngine(p.sc, p.itemsByID, p.itemOrder, p.uncitedOrder, p.clusters, p.citationModeExplicit)
	// Reuse per-item sort-key caches across re-resolves when sort keys do not depend
	// on document-wide citation-number assignment.
	if !p.sc.usesCitationNumber {
		if p.bibKeyCache == nil && p.style.Bibliography != nil && p.style.Bibliography.Sort != nil && len(p.style.Bibliography.Sort.Keys) > 0 {
			p.bibKeyCache = make(map[string][]sortValue, len(p.itemOrder))
		}
		if p.citKeyCache == nil && p.style.Citation != nil && p.style.Citation.Sort != nil && len(p.style.Citation.Sort.Keys) > 0 {
			p.citKeyCache = make(map[string][]sortValue, len(p.itemOrder))
		}
		eng.bibKeyCache = p.bibKeyCache
		eng.citKeyCache = p.citKeyCache
	}
	eng.run()
	p.engine = eng
	p.dirty = false
}
