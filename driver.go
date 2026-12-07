package citeproc

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/signalridge/citeproc-go/csl"
)

// resolvedCiteItem holds rendering metadata for one item inside a citation cluster.
type resolvedCiteItem struct {
	citeItem     CiteItem
	item         *csl.Item
	pos          itemPosition
	citeNum      int
	citeLabel    string
	disamb       disambParams
	nodes        []Node
	basePlain    string // plain rendering without cite-item prefix/suffix/locator (for disambiguation)
	rawBasePlain string // pre-citation-disambiguation basePlain (after standaloneGiven) for incremental bucketing
	namesPlain   string // rendered primary names text (for collapsing)
	yearPlain    string // rendered year text (for year-suffix collapsing)
	suffixIdx    int    // year-suffix index (for year-suffix-ranged collapsing)
	hasLocator   bool
	nameGroups   []renderedNameGroup
	checkedDis   bool
	sc           *styleContext
	layout       *csl.Layout
}

type resolvedCluster struct {
	cluster Cluster
	items   []*resolvedCiteItem
}

type prevSingleCite struct {
	id          string
	hadLocator  bool
	locator     string
	locType     csl.Locator
	noteNum     int
	multiInNote bool
}

// engine runs the multi-pass CSL resolution pipeline for a Processor snapshot.
type engine struct {
	sc                    *styleContext
	itemsByID             map[string]*csl.Item
	itemOrder             []string // insertion order of items
	uncitedOrder          []string // uncited item IDs to include in bibliography
	uncitedSet            map[string]bool
	clusters              []Cluster
	explicitCitations     bool
	citedSet              map[string]bool
	citedOrder            []string
	citedRank             map[string]int
	bibOrderDirty         bool
	citeNums              map[string]int
	citeLabels            map[string]string
	firstSeenNote         map[string]int
	bibOrder              []string // sorted bibliography item IDs
	itemDisamb            map[string]disambParams
	standaloneGiven       map[string]int
	standalonePrimaryOnly bool
	resolved              []*resolvedCluster
	err                   error

	// Incremental position & collision-detection state for O(1) collision-free sequential Cite().
	posInitialized         bool
	posSeen                map[string]bool
	posLastSeenNote        map[string]int
	posPrev                prevSingleCite
	incIndexReady          bool
	incByFamily            map[string]map[string]struct{}
	incRawPlainToID        map[string]string
	incRawBucket           map[string][]*resolvedCiteItem
	incBasePlainToID       map[string]string
	incItemRCIs            map[string][]*resolvedCiteItem
	incItemClusters        map[string][]int
	incFamYearIDs          map[string]map[string]struct{}
	incActiveDisambFamYear map[string]bool

	// Reusable scratch & slab allocators for the duration of this engine run.
	renderCtx     renderContext
	baseCtx       *renderContext
	citeScratch   []Node
	citeNodeSlab  []Node
	citeGroupSlab []Node
	sortScratch   *sortScratch

	// Cached initial (yearSuffix==0) sort keys so post-disambiguation re-sorts only
	// re-evaluate items that actually received a year suffix.
	bibKeyCache  map[string][]sortValue
	citKeyCache  map[string][]sortValue
	langContexts map[string]*styleContext // lazy per-language contexts for CSL-M localized layouts
	localeQuotes []localeQuotes           // 1-based indexed table for mixed-language citation clusters
	lqIdxByLang  map[string]uint16
}

func (e *engine) localeQuotesIdx(sc *styleContext) uint16 {
	if sc == nil || sc == e.sc {
		return 0
	}
	if e.lqIdxByLang == nil {
		e.lqIdxByLang = make(map[string]uint16, 4)
	}
	if idx, ok := e.lqIdxByLang[sc.lang]; ok {
		return idx
	}
	e.localeQuotes = append(e.localeQuotes, *sc.quotesConfig())
	idx := uint16(len(e.localeQuotes))
	e.lqIdxByLang[sc.lang] = idx
	return idx
}

func (e *engine) styleContextForLang(lang string) *styleContext {
	if lang == "" || strings.EqualFold(lang, e.sc.lang) {
		return e.sc
	}
	key := strings.ToLower(lang)
	if e.langContexts == nil {
		e.langContexts = make(map[string]*styleContext, 4)
	}
	if sc, ok := e.langContexts[key]; ok {
		return sc
	}
	sc := newStyleContext(e.sc.style, e.sc.extLocales, lang, e.sc.collator)
	sc.cjkFullShortName = e.sc.cjkFullShortName
	e.langContexts[key] = sc
	return sc
}

func newEngine(sc *styleContext, itemsByID map[string]*csl.Item, itemOrder []string, uncitedOrder []string, clusters []Cluster, explicitCitations bool) *engine {
	n := len(itemOrder)
	var citeLabels map[string]string
	if sc.usesCitationLabel {
		citeLabels = make(map[string]string, n)
	}
	var uncitedSet map[string]bool
	if len(uncitedOrder) > 0 {
		uncitedSet = make(map[string]bool, len(uncitedOrder))
		for _, id := range uncitedOrder {
			uncitedSet[id] = true
		}
	}
	return &engine{
		sc:                sc,
		itemsByID:         itemsByID,
		itemOrder:         itemOrder,
		uncitedOrder:      uncitedOrder,
		uncitedSet:        uncitedSet,
		clusters:          clusters,
		explicitCitations: explicitCitations,
		citeNums:          make(map[string]int, n),
		citeLabels:        citeLabels,
		itemDisamb:        make(map[string]disambParams),
	}
}

func (e *engine) needsDisambiguation() bool {
	cit := e.sc.style.Citation
	if cit == nil {
		return false
	}
	return cit.DisambiguateAddYearSuffix ||
		cit.DisambiguateAddGivenname ||
		cit.DisambiguateAddNames ||
		e.sc.usesDisambiguateCond
}

func (e *engine) run() {
	// Step 1: Collect cited item IDs in order of first citation appearance.
	totalCiteItems := 0
	for _, cl := range e.clusters {
		totalCiteItems += len(cl.Items)
	}
	var citedSet map[string]bool
	var citedOrder []string
	var citedRank map[string]int
	if totalCiteItems > 0 {
		citedSet = make(map[string]bool, totalCiteItems)
		citedOrder = make([]string, 0, totalCiteItems)
		citedRank = make(map[string]int, totalCiteItems)
		for _, cl := range e.clusters {
			for _, ci := range cl.Items {
				if _, exists := e.itemsByID[ci.ID]; !exists {
					continue
				}
				if !citedSet[ci.ID] {
					citedSet[ci.ID] = true
					citedRank[ci.ID] = len(citedOrder)
					citedOrder = append(citedOrder, ci.ID)
				}
			}
		}
	}
	e.citedSet = citedSet
	e.citedOrder = citedOrder
	e.citedRank = citedRank
	e.bibOrderDirty = false

	// If no clusters were cited, no uncited items were registered, AND the processor
	// has never entered explicit citation/document mode, fall back to all added items
	// (bibliography-only export). Otherwise include cited items plus any registered
	// uncited items present in the catalog.
	var bibIDs []string
	if len(citedOrder) == 0 && len(e.uncitedOrder) == 0 && !e.explicitCitations {
		bibIDs = append([]string(nil), e.itemOrder...)
	} else {
		bibIDs = make([]string, 0, len(citedOrder)+len(e.uncitedOrder))
		bibIDs = append(bibIDs, citedOrder...)
		for _, id := range e.uncitedOrder {
			if _, exists := e.itemsByID[id]; !exists {
				continue
			}
			if !citedSet[id] {
				bibIDs = append(bibIDs, id)
			}
		}
	}

	// Compute auto citation-labels only if the style actually references citation-label.
	if e.sc.usesCitationLabel {
		for _, id := range bibIDs {
			if it := e.itemsByID[id]; it != nil {
				e.citeLabels[id] = generateCitationLabel(it)
			}
		}
	}

	// Step 2: Two-stage citation-number assignment.
	// Stage 1: Assign initial 1..N in first-citation appearance order before sorting,
	// so macro-wrapped and descending citation-number bibliography sorts have valid numbers.
	for i, id := range bibIDs {
		e.citeNums[id] = i + 1
	}
	bibHasSort := e.sc.style.Bibliography != nil && e.sc.style.Bibliography.Sort != nil &&
		len(e.sc.style.Bibliography.Sort.Keys) > 0
	bibRenumbersCiteNum := e.sc.usesCitationNumber && bibHasSort &&
		!isCitationNumberSortKey(e.sc.style, e.sc.style.Bibliography.Sort.Keys[0])
	if bibHasSort {
		if bibRenumbersCiteNum || len(e.clusters) == 0 {
			sorted := e.sortItemIDs(bibIDs, e.sc.style.Bibliography.Sort)
			e.bibOrder = sorted
			// Stage 2: Renumber citation-number to match bibliography sort order unless the
			// primary sort key already sorts by citation-number (directly or via macro).
			if !isCitationNumberSortKey(e.sc.style, e.sc.style.Bibliography.Sort.Keys[0]) {
				for i, id := range sorted {
					e.citeNums[id] = i + 1
				}
			}
		} else {
			// Defer full bibliography sorting until Bibliography() is called;
			// assignYearSuffixes sorts only the colliding subgroup in citedOrder.
			e.bibOrderDirty = true
		}
	} else {
		e.bibOrder = append([]string(nil), bibIDs...)
	}

	if e.sc.style.Citation == nil || e.sc.style.Citation.Layout == nil {
		return
	}

	// If no clusters were cited (bibliography-only mode), run disambiguation over a synthetic
	// cluster of all bibOrder items so bibliography entries receive year-suffixes / given-name expansion!
	if len(e.clusters) == 0 {
		if len(bibIDs) > 1 && (e.sc.style.Citation.DisambiguateAddYearSuffix ||
			e.sc.style.Citation.DisambiguateAddGivenname ||
			e.sc.style.Citation.DisambiguateAddNames) {
			syn := Cluster{NoteIndex: 1}
			for _, id := range e.bibOrder {
				syn.Items = append(syn.Items, CiteItem{ID: id})
			}
			origClusters := e.clusters
			e.clusters = []Cluster{syn}
			e.buildResolvedClusters()
			e.computePositions()
			e.renderAllCitations()
			yearSuffixChanged := e.disambiguate()
			e.clusters = origClusters
			e.resolved = nil
			if yearSuffixChanged && e.sc.style.Bibliography != nil && e.sc.style.Bibliography.Sort != nil {
				e.bibOrder = e.sortItemIDs(bibIDs, e.sc.style.Bibliography.Sort)
			}
		}
		return
	}

	// Step 3: Build resolved clusters, sort within each cluster (if <citation><sort>),
	// and compute positions (first, subsequent, ibid, ibid-with-locator, near-note, first-reference-note-number).
	e.buildResolvedClusters()
	e.computePositions()

	// Step 4: Initial render of all citation items.
	e.renderAllCitations()

	// Step 5: Disambiguation (author-name disambiguation + citation disambiguation).
	yearSuffixChanged := false
	if e.needsDisambiguation() {
		yearSuffixChanged = e.disambiguate()
	}

	// Step 6: Re-sort citation clusters when year-suffixes changed or when author-year
	// grouped sorting is active (using post-disambiguation rendered namesPlain), and
	// re-sort materialized bibOrder if year-suffixes changed.
	if yearSuffixChanged && !e.bibOrderDirty && e.sc.style.Bibliography != nil && e.sc.style.Bibliography.Sort != nil {
		e.bibOrder = e.sortItemIDs(bibIDs, e.sc.style.Bibliography.Sort)
	}
	if e.sc.style.Citation.Sort != nil && (yearSuffixChanged || e.usesGroupedSort()) {
		grouped := e.usesGroupedSort()
		orderChanged := false
		for _, rc := range e.resolved {
			if len(rc.items) > 1 && e.sortResolvedCluster(rc, e.sc.style.Citation.Sort, grouped) {
				orderChanged = true
			}
		}
		if orderChanged && e.sc.usesPositionCond {
			var oldPos []itemPosition
			for _, rc := range e.resolved {
				for _, rci := range rc.items {
					oldPos = append(oldPos, rci.pos)
				}
			}
			e.computePositions()
			idx := 0
			for _, rc := range e.resolved {
				for _, rci := range rc.items {
					if rci.pos != oldPos[idx] {
						e.renderOneCiteItem(rci)
					}
					idx++
				}
			}
		}
	}
}

func (e *engine) buildOneResolvedCluster(cl Cluster) *resolvedCluster {
	rc := &resolvedCluster{
		cluster: cl,
		items:   make([]*resolvedCiteItem, 0, len(cl.Items)),
	}
	for _, item := range cl.Items {
		entry, ok := e.itemsByID[item.ID]
		if !ok {
			continue
		}
		rc.items = append(rc.items, &resolvedCiteItem{
			citeItem:   item,
			item:       entry,
			citeNum:    e.citeNums[item.ID],
			citeLabel:  e.citeLabels[item.ID],
			hasLocator: item.Locator != "",
		})
	}
	if e.sc.style.Citation != nil && e.sc.style.Citation.Sort != nil {
		e.sortResolvedCluster(rc, e.sc.style.Citation.Sort, false)
	}
	return rc
}

func (e *engine) buildResolvedClusters() {
	e.resolved = make([]*resolvedCluster, len(e.clusters))
	for ci, cl := range e.clusters {
		e.resolved[ci] = e.buildOneResolvedCluster(cl)
	}
}

func (e *engine) sortItemIDs(ids []string, sortSpec *csl.Sort) []string {
	out := append([]string(nil), ids...)
	if sortSpec == nil || len(sortSpec.Keys) == 0 || len(out) <= 1 {
		return out
	}
	numKeys := len(sortSpec.Keys)
	if e.sortScratch == nil {
		e.sortScratch = &sortScratch{
			nodes:     make([]Node, 0, 32),
			groupSlab: make([]Node, 0, 32),
		}
	}
	type keyed struct {
		id   string
		keys []sortValue
	}
	arr := make([]keyed, len(out))
	keySlab := make([]sortValue, len(out)*numKeys)
	if e.bibKeyCache == nil {
		e.bibKeyCache = make(map[string][]sortValue, len(out))
	}
	for i, id := range out {
		if cached, ok := e.bibKeyCache[id]; ok {
			arr[i] = keyed{id: id, keys: cached}
			continue
		}
		it := e.itemsByID[id]
		ks := keySlab[i*numKeys : (i+1)*numKeys : (i+1)*numKeys]
		for ki, k := range sortSpec.Keys {
			var err error
			ks[ki], err = evalSortKey(e.sc, it, k, e.citeNums[id], e.citeLabels[id], 0, e.sc.bibNameOpts, e.sortScratch)
			if err != nil && e.err == nil {
				e.err = err
			}
		}
		e.bibKeyCache[id] = ks
		arr[i] = keyed{id: id, keys: ks}
	}
	sort.SliceStable(arr, func(i, j int) bool {
		for ki, k := range sortSpec.Keys {
			if c := compareSortValues(arr[i].keys[ki], arr[j].keys[ki], k.Direction, e.sc.lang, e.sc.collator); c != 0 {
				return c < 0
			}
		}
		return false
	})
	for i, k := range arr {
		out[i] = k.id
	}
	return out
}

// groupedAuthorKeyText builds the author sort key for grouped citation sorting
// from the visible rendered names (omitting conjunctions like "and"/"&" and "et al."
// so multi-author citations sort by author names rather than conjunction words).
func (e *engine) groupedAuthorKeyText(rci *resolvedCiteItem) string {
	if len(rci.nameGroups) == 0 || rci.nameGroups[0].shown == 0 {
		return rci.namesPlain
	}
	ng := rci.nameGroups[0]
	limit := ng.shown
	if limit > len(ng.names) {
		limit = len(ng.names)
	}
	var sb strings.Builder
	for i := 0; i < limit; i++ {
		if i > 0 {
			sb.WriteByte(' ')
		}
		pn := parseNameParts(ng.names[i])
		if pn.literal != "" {
			sb.WriteString(pn.literal)
			continue
		}
		sb.WriteString(pn.family)
		if pn.given != "" {
			ik := parsedNameIdentityKey(pn)
			includeGiven := e.standaloneGiven[ik] > 0 || rci.disamb.givenNameExpansion[ik] > 0 || strings.Contains(rci.namesPlain, pn.given)
			if includeGiven {
				sb.WriteByte(' ')
				sb.WriteString(pn.given)
			}
		}
	}
	if sb.Len() == 0 {
		return rci.namesPlain
	}
	return sb.String()
}

// usesGroupedSort reports whether citation sorting should perform citeproc-js
// author-grouped sorting (breaking sort ties by rendered author string and keeping
// same-author cites grouped under their leading sort key).
func (e *engine) usesGroupedSort() bool {
	cit := e.sc.style.Citation
	if cit == nil || cit.Sort == nil || len(cit.Sort.Keys) == 0 {
		return false
	}
	if cit.Collapse == csl.CollapseCitationNumber || isCitationNumberSortKey(e.sc.style, cit.Sort.Keys[0]) {
		return false
	}
	if cit.CiteGroupDelimiter != nil && !e.sc.usesPositionCond && !e.sc.usesCitationNumber {
		return true
	}
	return e.sc.style.Class == csl.ClassInText &&
		(cit.Collapse == csl.CollapseYear || cit.Collapse == csl.CollapseYearSuffix || cit.Collapse == csl.CollapseYearSuffixRanged)
}

func (e *engine) sortResolvedCluster(rc *resolvedCluster, sortSpec *csl.Sort, grouped bool) bool {
	if sortSpec == nil || len(sortSpec.Keys) == 0 || len(rc.items) <= 1 {
		return false
	}
	numKeys := len(sortSpec.Keys)
	if e.sortScratch == nil {
		e.sortScratch = &sortScratch{
			nodes:     make([]Node, 0, 32),
			groupSlab: make([]Node, 0, 32),
		}
	}
	type keyed struct {
		item        *resolvedCiteItem
		keys        []sortValue
		authorStr   string
		authorKey   sortValue
		groupKey    sortValue
		groupRank   int
		memberOrder int
	}
	arr := make([]keyed, len(rc.items))
	keySlab := make([]sortValue, len(rc.items)*numKeys)
	if e.citKeyCache == nil && len(e.itemDisamb) == 0 {
		e.citKeyCache = make(map[string][]sortValue, len(rc.items))
	}
	for i, rci := range rc.items {
		id := rci.item.ID
		ys := e.itemDisamb[id].yearSuffix
		var ks []sortValue
		if ys == 0 && e.citKeyCache != nil {
			if cached, ok := e.citKeyCache[id]; ok {
				ks = cached
			}
		}
		if ks == nil {
			ks = keySlab[i*numKeys : (i+1)*numKeys : (i+1)*numKeys]
			for ki, k := range sortSpec.Keys {
				var err error
				ks[ki], err = evalSortKey(e.sc, rci.item, k, rci.citeNum, rci.citeLabel, ys, e.sc.citNameOpts, e.sortScratch)
				if err != nil && e.err == nil {
					e.err = err
				}
			}
			if ys == 0 && e.citKeyCache != nil {
				e.citKeyCache[id] = ks
			}
		}
		k := keyed{item: rci, keys: ks}
		if grouped {
			k.authorStr = rci.namesPlain
			if k.authorStr == "" {
				k.authorKey = sortValue{empty: true}
			} else {
				k.authorKey = makeSortValueFromText(e.groupedAuthorKeyText(rci))
				if e.sc.collator != nil && !k.authorKey.isNum && !k.authorKey.isDate {
					k.authorKey.collKey = normalizeCollatorText(k.authorKey.raw)
				}
			}
		}
		arr[i] = k
	}
	if grouped {
		firstDir := sortSpec.Keys[0].Direction
		// Phase 1: Group items by rendered author string and sort within each group
		// by the style's citation sort keys.
		sort.SliceStable(arr, func(i, j int) bool {
			if c := compareSortValues(arr[i].authorKey, arr[j].authorKey, firstDir, e.sc.lang, e.sc.collator); c != 0 {
				return c < 0
			}
			for ki, k := range sortSpec.Keys {
				if c := compareSortValues(arr[i].keys[ki], arr[j].keys[ki], k.Direction, e.sc.lang, e.sc.collator); c != 0 {
					return c < 0
				}
			}
			return false
		})
		// Assign each author group the leading item's primary sort key and author rank.
		var leaderKey sortValue
		leaderRank := 0
		for i := range arr {
			if i == 0 || arr[i].authorStr == "" || arr[i].authorStr != arr[i-1].authorStr {
				leaderKey = arr[i].keys[0]
				leaderRank = i
			}
			arr[i].groupKey = leaderKey
			arr[i].groupRank = leaderRank
			arr[i].memberOrder = i
		}
		// Phase 2: Sort author groups by their leading primary sort key, breaking ties
		// by author order (groupRank) and keeping group members in sorted order.
		sort.SliceStable(arr, func(i, j int) bool {
			if c := compareSortValues(arr[i].groupKey, arr[j].groupKey, firstDir, e.sc.lang, e.sc.collator); c != 0 {
				return c < 0
			}
			if arr[i].groupRank != arr[j].groupRank {
				return arr[i].groupRank < arr[j].groupRank
			}
			return arr[i].memberOrder < arr[j].memberOrder
		})
	} else {
		sort.SliceStable(arr, func(i, j int) bool {
			for ki, k := range sortSpec.Keys {
				if c := compareSortValues(arr[i].keys[ki], arr[j].keys[ki], k.Direction, e.sc.lang, e.sc.collator); c != 0 {
					return c < 0
				}
			}
			return false
		})
	}
	changed := false
	for i, k := range arr {
		if rc.items[i] != k.item {
			changed = true
			rc.items[i] = k.item
		}
	}
	return changed
}

func (e *engine) computePositions() {
	e.posInitialized = false
	if len(e.resolved) == 1 && len(e.resolved[0].items) == 1 {
		rci := e.resolved[0].items[0]
		rci.pos = itemPosition{isFirst: true}
		if e.sc.usesFirstRefNoteNum {
			noteNum := e.resolved[0].cluster.NoteIndex
			if noteNum <= 0 && e.sc.style.Class == csl.ClassNote {
				noteNum = 1
			}
			if noteNum > 0 {
				e.firstSeenNote = map[string]int{rci.item.ID: noteNum}
			}
		}
		return
	}

	nearDist := e.nearNoteDistance()
	if e.sc.style.Class == csl.ClassNote {
		hasZero, hasPos := false, false
		for _, rc := range e.resolved {
			if rc.cluster.NoteIndex <= 0 {
				hasZero = true
			} else {
				hasPos = true
			}
			if hasZero && hasPos {
				break
			}
		}
		if hasZero && hasPos {
			// Match citeproc-js: when a note-class document mixes in-text
			// citations (NoteIndex == 0) and footnote citations (NoteIndex > 0),
			// track position/ibid state independently for each stream.
			e.initPositionState()
			for ci, rc := range e.resolved {
				if rc.cluster.NoteIndex <= 0 {
					e.computePositionsForCluster(ci, nearDist, false)
				}
			}
			e.initPositionState()
			for ci, rc := range e.resolved {
				if rc.cluster.NoteIndex > 0 {
					e.computePositionsForCluster(ci, nearDist, true)
				}
			}
			e.posInitialized = false
			return
		}
	}

	e.initPositionState()
	for ci := range e.resolved {
		e.computePositionsForCluster(ci, nearDist, true)
	}
}

func (e *engine) nearNoteDistance() int {
	if e.sc.style.Citation != nil {
		return e.sc.style.Citation.NearNoteDistance
	}
	return 5
}

func (e *engine) initPositionState() {
	if e.sc.usesFirstRefNoteNum {
		e.firstSeenNote = make(map[string]int)
	} else {
		e.firstSeenNote = nil
	}
	e.posLastSeenNote = make(map[string]int)
	e.posSeen = make(map[string]bool)
	e.posPrev = prevSingleCite{}
	e.posInitialized = true
}

func (e *engine) computePositionsForCluster(ci int, nearDist int, synthNoteNum bool) {
	rc := e.resolved[ci]
	noteNum := rc.cluster.NoteIndex
	if synthNoteNum && noteNum <= 0 && e.sc.style.Class == csl.ClassNote {
		noteNum = ci + 1
	}

	for ii, rci := range rc.items {
		id := rci.item.ID
		pos := itemPosition{}

		if !e.posSeen[id] {
			pos.isFirst = true
			e.posSeen[id] = true
			if e.firstSeenNote != nil && noteNum > 0 {
				e.firstSeenNote[id] = noteNum
			}
		} else {
			pos.isSubsequent = true
			if e.firstSeenNote != nil {
				pos.firstReferenceNoteNum = e.firstSeenNote[id]
			}
			if noteNum > 0 && e.posLastSeenNote[id] > 0 && (noteNum-e.posLastSeenNote[id]) <= nearDist {
				pos.isNearNote = true
			}

			// Determine ibid / ibid-with-locator per CSL 1.0.2 Choose (position rules a and b).
			var prevID string
			var prevHasLoc bool
			var prevLoc string
			var prevLocType csl.Locator

			if ii > 0 {
				p := rc.items[ii-1]
				prevID = p.item.ID
				prevHasLoc = p.hasLocator
				prevLoc = p.citeItem.Locator
				prevLocType = p.citeItem.LocatorType
			} else if e.posPrev.id != "" && !(noteNum > 0 && e.posPrev.noteNum != noteNum && e.posPrev.multiInNote) {
				prevID = e.posPrev.id
				prevHasLoc = e.posPrev.hadLocator
				prevLoc = e.posPrev.locator
				prevLocType = e.posPrev.locType
			}

			if prevID == id {
				if !prevHasLoc && !rci.hasLocator {
					pos.isIbid = true
				} else if rci.hasLocator {
					if !prevHasLoc || prevLoc != rci.citeItem.Locator || prevLocType != rci.citeItem.LocatorType {
						pos.isIbidWithLocator = true
					} else {
						pos.isIbid = true
					}
				}
				// If prevHasLoc && !rci.hasLocator -> NOT ibid, only subsequent!
			}
		}

		rci.pos = pos
		if noteNum > 0 {
			e.posLastSeenNote[id] = noteNum
		}
	}

	if len(rc.items) == 1 {
		sameNote := noteNum > 0 && e.posPrev.noteNum == noteNum
		multi := sameNote && (e.posPrev.multiInNote || (e.posPrev.id != "" && e.posPrev.id != rc.items[0].item.ID))
		e.posPrev = prevSingleCite{
			id:          rc.items[0].item.ID,
			hadLocator:  rc.items[0].hasLocator,
			locator:     rc.items[0].citeItem.Locator,
			locType:     rc.items[0].citeItem.LocatorType,
			noteNum:     noteNum,
			multiInNote: multi,
		}
	} else {
		e.posPrev = prevSingleCite{
			noteNum:     noteNum,
			multiInNote: len(rc.items) > 1,
		}
	}
}

// appendClusterIncremental appends one cluster to an already-resolved engine in
// O(len(cl.Items)) time whenever the append cannot alter any earlier citation's
// numbering, position, or disambiguation state. Whenever a collision or cross-cluster
// dependency is detected, it returns false so Processor falls back to a full
// engine.run(), guaranteeing exact, deterministic equivalence with SetClusters.
func (e *engine) appendClusterIncremental(cl Cluster) bool {
	cit := e.sc.style.Citation
	if cit == nil || cit.Layout == nil {
		return false
	}

	bib := e.sc.style.Bibliography
	bibHasSort := bib != nil && bib.Sort != nil && len(bib.Sort.Keys) > 0
	bibRenumbersCiteNum := e.sc.usesCitationNumber && bibHasSort && !isCitationNumberSortKey(e.sc.style, bib.Sort.Keys[0])

	needsDis := e.needsDisambiguation()
	// Position- or et-al-subsequent-dependent disambiguation can interact across
	// clusters in ways that require full document resolution.
	if needsDis && (e.sc.usesPositionCond || e.sc.usesEtAlSubsequent) {
		return false
	}

	// Mixed in-text (NoteIndex == 0) and footnote (NoteIndex > 0) streams in a
	// note-class document require two-stream position tracking via computePositions.
	if e.sc.style.Class == csl.ClassNote && len(e.resolved) > 0 {
		clZero := cl.NoteIndex <= 0
		for _, prev := range e.resolved {
			if (prev.cluster.NoteIndex <= 0) != clZero {
				return false
			}
		}
	}

	// Track which items in cl are newly cited vs already cited.
	var newlyCited map[string]bool
	for _, ci := range cl.Items {
		if _, exists := e.itemsByID[ci.ID]; !exists {
			continue
		}
		if !e.citedSet[ci.ID] {
			if bibRenumbersCiteNum {
				return false
			}
			if e.uncitedSet[ci.ID] {
				return false
			}
			if e.citedSet == nil {
				e.citedSet = make(map[string]bool, len(e.citedOrder)+len(cl.Items))
				e.citedRank = make(map[string]int, len(e.citedOrder)+len(cl.Items))
				for i, id := range e.citedOrder {
					e.citedSet[id] = true
					e.citedRank[id] = i
				}
			}
			e.citedSet[ci.ID] = true
			if e.citedRank == nil {
				e.citedRank = make(map[string]int, len(e.citedOrder)+len(cl.Items))
				for i, id := range e.citedOrder {
					e.citedRank[id] = i
				}
			}
			e.citedRank[ci.ID] = len(e.citedOrder)
			e.citedOrder = append(e.citedOrder, ci.ID)
			if newlyCited == nil {
				newlyCited = make(map[string]bool, len(cl.Items))
			}
			newlyCited[ci.ID] = true
			e.citeNums[ci.ID] = len(e.citedOrder)
			if e.sc.usesCitationLabel {
				e.citeLabels[ci.ID] = generateCitationLabel(e.itemsByID[ci.ID])
			}
			if bibHasSort || len(e.uncitedOrder) > 0 {
				e.bibOrderDirty = true
			} else {
				e.bibOrder = append(e.bibOrder, ci.ID)
			}
		}
	}

	// Ensure incremental position tracker is initialized from any prior clusters.
	nearDist := e.nearNoteDistance()
	if !e.posInitialized {
		e.initPositionState()
		for prevCI := range e.resolved {
			e.computePositionsForCluster(prevCI, nearDist, true)
		}
	}

	// Ensure incremental collision-detection index is built before appending.
	checkStandalone := needsDis && cit.DisambiguateAddGivenname && cit.GivennameDisambiguationRule != csl.DisambByCite
	if needsDis && !e.incIndexReady {
		e.buildIncrementalCollisionIndex(checkStandalone, cit.GivennameDisambiguationRule)
	}

	// Append and resolve the new cluster only.
	e.clusters = append(e.clusters, cl)
	rc := e.buildOneResolvedCluster(cl)
	ci := len(e.resolved)
	e.resolved = append(e.resolved, rc)
	e.computePositionsForCluster(ci, nearDist, true)

	for _, rci := range rc.items {
		e.renderOneCiteItem(rci)
		if e.err != nil {
			return true
		}
		if e.incItemRCIs != nil {
			e.incItemRCIs[rci.item.ID] = append(e.incItemRCIs[rci.item.ID], rci)
		}
		if e.incItemClusters != nil {
			e.incItemClusters[rci.item.ID] = append(e.incItemClusters[rci.item.ID], ci)
		}
	}

	if cit.Sort != nil && len(rc.items) > 1 && e.usesGroupedSort() {
		if e.sortResolvedCluster(rc, cit.Sort, true) && e.sc.usesPositionCond {
			return false
		}
	}

	if !needsDis {
		return true
	}

	// 1. Standalone given-name check: if rc introduces a new distinct person for any
	//    family name that now has >= 2 distinct people, fall back to full resolution.
	if checkStandalone {
		if e.recordAndCheckStandaloneCollision(rc.items, cit.GivennameDisambiguationRule) {
			return false
		}
	}

	// 2. Citation basePlain / rawBasePlain collision check.
	//    Fast-path pure identical-author year-suffix collisions in O(|bucket|);
	//    fall back to full resolution for any other collision.
	var yearSuffixBuckets []string
	for _, rci := range rc.items {
		if rci.basePlain == "" || rci.pos.isIbid || rci.pos.isIbidWithLocator || rci.citeItem.SuppressAuthor {
			continue
		}
		if cit.DisambiguateAddNames && len(rci.nameGroups) > 0 && len(rci.nameGroups[0].names) > 0 {
			fy := disambFirstNameKey(rci.nameGroups[0].names[0], cit.DisambiguateAddGivenname) + "\x00" + rci.yearPlain
			if newlyCited[rci.item.ID] && e.incActiveDisambFamYear[fy] {
				// Only allow if it joins an existing rawBasePlain bucket that qualifies for pure year-suffix.
				if rci.rawBasePlain == "" {
					return false
				}
				if _, exists := e.incRawPlainToID[rci.rawBasePlain]; !exists {
					return false
				}
			}
			if e.incFamYearIDs == nil {
				e.incFamYearIDs = make(map[string]map[string]struct{})
			}
			if e.incFamYearIDs[fy] == nil {
				e.incFamYearIDs[fy] = make(map[string]struct{}, 2)
			}
			e.incFamYearIDs[fy][rci.item.ID] = struct{}{}
		}

		rawCollided := false
		if rci.rawBasePlain != "" {
			if prevID, exists := e.incRawPlainToID[rci.rawBasePlain]; exists && prevID != rci.item.ID {
				rawCollided = true
			} else if !exists {
				e.incRawPlainToID[rci.rawBasePlain] = rci.item.ID
			}
			e.addToIncRawBucket(rci.rawBasePlain, rci)
		}

		baseCollided := false
		if prevID, exists := e.incBasePlainToID[rci.basePlain]; exists && prevID != rci.item.ID {
			baseCollided = true
		}

		if rawCollided || baseCollided {
			// Check if this is a pure identical-author year-suffix bucket.
			if rci.rawBasePlain == "" || !cit.DisambiguateAddYearSuffix || e.sc.usesDisambiguateCond {
				return false
			}
			yearSuffixBuckets = append(yearSuffixBuckets, rci.rawBasePlain)
			continue
		}
		e.incBasePlainToID[rci.basePlain] = rci.item.ID
	}

	if len(yearSuffixBuckets) > 0 {
		seenKey := make(map[string]bool, len(yearSuffixBuckets))
		for _, k := range yearSuffixBuckets {
			if seenKey[k] {
				continue
			}
			seenKey[k] = true
			if !e.resolvePureYearSuffixBucket(k, cit) {
				return false
			}
		}
	}

	return true
}

func (e *engine) addToIncRawBucket(key string, rci *resolvedCiteItem) {
	grp := e.incRawBucket[key]
	for _, existing := range grp {
		if existing.item.ID == rci.item.ID {
			return
		}
	}
	e.incRawBucket[key] = append(grp, rci)
}

// resolvePureYearSuffixBucket resolves a rawBasePlain collision bucket in O(|bucket|)
// when it is provably equivalent to batch engine.run(): all items in the bucket have
// identical name groups, no internal family collision, no extraNames/givenNameExpansion,
// and (if truncated under disambiguate-add-names) no outside items share (firstFam, year).
func (e *engine) resolvePureYearSuffixBucket(rawKey string, cit *csl.Citation) bool {
	bucket := e.incRawBucket[rawKey]
	if len(bucket) < 2 {
		return false
	}
	rep := bucket[0]
	for _, rci := range bucket {
		d := e.itemDisamb[rci.item.ID]
		if d.extraNames != 0 || d.disambiguateLevel != 0 || len(d.givenNameExpansion) > 0 {
			return false
		}
		if !sameRenderedNameGroups(rep.nameGroups, rci.nameGroups) {
			return false
		}
	}
	// If DisambiguateAddGivenname is enabled, bail out if a single item contains two
	// distinct people sharing a family name (tryAddGivenNamesInGroup could expand them).
	if cit.DisambiguateAddGivenname && hasInternalFamilyCollision(rep.nameGroups, cit.GivennameDisambiguationRule) {
		return false
	}
	// If DisambiguateAddNames is enabled and the primary name group is truncated,
	// ensure no item outside this bucket shares (firstAuthorKey, yearPlain) so
	// rollback is guaranteed to leave extraNames == 0.
	if cit.DisambiguateAddNames && len(rep.nameGroups) > 0 && len(rep.nameGroups[0].names) > 0 {
		fy := disambFirstNameKey(rep.nameGroups[0].names[0], cit.DisambiguateAddGivenname) + "\x00" + rep.yearPlain
		if rep.nameGroups[0].truncated && len(e.incFamYearIDs[fy]) != len(bucket) {
			return false
		}
		if e.incActiveDisambFamYear == nil {
			e.incActiveDisambFamYear = make(map[string]bool)
		}
		e.incActiveDisambFamYear[fy] = true
	}

	// Order bucket deterministically in citedOrder (or materialized bibOrder), then by bibliography sort keys.
	orderedIDs := make([]string, len(bucket))
	for i, rci := range bucket {
		orderedIDs[i] = rci.item.ID
	}
	if !e.bibOrderDirty {
		bibRank := make(map[string]int, len(e.bibOrder))
		for i, id := range e.bibOrder {
			bibRank[id] = i
		}
		sort.SliceStable(orderedIDs, func(i, j int) bool {
			return bibRank[orderedIDs[i]] < bibRank[orderedIDs[j]]
		})
	} else {
		sort.SliceStable(orderedIDs, func(i, j int) bool {
			return e.citedRank[orderedIDs[i]] < e.citedRank[orderedIDs[j]]
		})
		if e.sc.style.Bibliography != nil && e.sc.style.Bibliography.Sort != nil && len(e.sc.style.Bibliography.Sort.Keys) > 0 {
			orderedIDs = e.sortItemIDs(orderedIDs, e.sc.style.Bibliography.Sort)
		}
	}

	var changedIDs []string
	for i, id := range orderedIDs {
		idx := i + 1
		d := e.itemDisamb[id]
		if d.yearSuffix != idx {
			d.yearSuffix = idx
			e.itemDisamb[id] = d
			changedIDs = append(changedIDs, id)
		}
	}
	if len(changedIDs) == 0 {
		return true
	}
	// Re-render only the affected items in deterministic order.
	for _, id := range changedIDs {
		for _, rci := range e.incItemRCIs[id] {
			e.renderOneCiteItem(rci)
			if e.err != nil {
				return true
			}
			if rci.basePlain != "" && !rci.pos.isIbid && !rci.pos.isIbidWithLocator && !rci.citeItem.SuppressAuthor {
				if prevID, exists := e.incBasePlainToID[rci.basePlain]; exists && prevID != id {
					// Suffixed rendering unexpectedly collided with another item.
					return false
				}
				e.incBasePlainToID[rci.basePlain] = id
			}
		}
	}
	if cit.Sort != nil && e.incItemClusters != nil {
		grouped := e.usesGroupedSort()
		seenCI := make(map[int]bool, len(changedIDs))
		for _, id := range changedIDs {
			for _, ci := range e.incItemClusters[id] {
				if !seenCI[ci] {
					seenCI[ci] = true
					e.sortResolvedCluster(e.resolved[ci], cit.Sort, grouped)
				}
			}
		}
	}
	return true
}

func sameRenderedNameGroups(a, b []renderedNameGroup) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].shown != b[i].shown || a[i].truncated != b[i].truncated || len(a[i].names) != len(b[i].names) {
			return false
		}
		for j := range a[i].names {
			if nameIdentityKey(a[i].names[j]) != nameIdentityKey(b[i].names[j]) {
				return false
			}
		}
	}
	return true
}

func hasInternalFamilyCollision(groups []renderedNameGroup, rule csl.DisambiguationRule) bool {
	primaryOnly := rule == csl.DisambPrimaryName || rule == csl.DisambPrimaryNameWithInitials
	var seen map[string]string // familyKey -> first identityKey
	for gi, ng := range groups {
		if primaryOnly && gi > 0 {
			break
		}
		limit := ng.shown
		if primaryOnly && limit > 1 {
			limit = 1
		}
		for i := 0; i < limit && i < len(ng.names); i++ {
			pn := parseNameParts(ng.names[i])
			if pn.literal != "" || pn.given == "" {
				continue
			}
			fk := parsedNameFamilyKey(pn)
			ik := parsedNameIdentityKey(pn)
			if seen == nil {
				seen = make(map[string]string, 4)
			}
			if prev, ok := seen[fk]; ok && prev != ik {
				return true
			}
			seen[fk] = ik
		}
	}
	return false
}

func (e *engine) buildIncrementalCollisionIndex(checkStandalone bool, rule csl.DisambiguationRule) {
	n := len(e.citedOrder) + 8
	e.incRawPlainToID = make(map[string]string, n)
	e.incRawBucket = make(map[string][]*resolvedCiteItem, n)
	e.incBasePlainToID = make(map[string]string, n)
	e.incItemRCIs = make(map[string][]*resolvedCiteItem, n)
	cit := e.sc.style.Citation
	if cit != nil && cit.Sort != nil {
		e.incItemClusters = make(map[string][]int, n)
	}
	if checkStandalone {
		e.incByFamily = make(map[string]map[string]struct{}, n)
	}
	trackAddNames := cit != nil && cit.DisambiguateAddNames
	if trackAddNames {
		e.incFamYearIDs = make(map[string]map[string]struct{}, n)
	}
	for ci, rc := range e.resolved {
		for _, rci := range rc.items {
			e.incItemRCIs[rci.item.ID] = append(e.incItemRCIs[rci.item.ID], rci)
			if e.incItemClusters != nil {
				e.incItemClusters[rci.item.ID] = append(e.incItemClusters[rci.item.ID], ci)
			}
			if rci.basePlain != "" && !rci.pos.isIbid && !rci.pos.isIbidWithLocator && !rci.citeItem.SuppressAuthor {
				if rci.rawBasePlain != "" {
					if _, exists := e.incRawPlainToID[rci.rawBasePlain]; !exists {
						e.incRawPlainToID[rci.rawBasePlain] = rci.item.ID
					}
					e.addToIncRawBucket(rci.rawBasePlain, rci)
				}
				if _, exists := e.incBasePlainToID[rci.basePlain]; !exists {
					e.incBasePlainToID[rci.basePlain] = rci.item.ID
				}
				if trackAddNames && len(rci.nameGroups) > 0 && len(rci.nameGroups[0].names) > 0 {
					fy := disambFirstNameKey(rci.nameGroups[0].names[0], cit.DisambiguateAddGivenname) + "\x00" + rci.yearPlain
					if e.incFamYearIDs[fy] == nil {
						e.incFamYearIDs[fy] = make(map[string]struct{}, 2)
					}
					e.incFamYearIDs[fy][rci.item.ID] = struct{}{}
					d := e.itemDisamb[rci.item.ID]
					if d.extraNames > 0 || d.yearSuffix > 0 {
						if e.incActiveDisambFamYear == nil {
							e.incActiveDisambFamYear = make(map[string]bool)
						}
						e.incActiveDisambFamYear[fy] = true
					}
				}
			}
		}
		if checkStandalone {
			e.recordAndCheckStandaloneCollision(rc.items, rule)
		}
	}
	e.incIndexReady = true
}

// recordAndCheckStandaloneCollision records visible personal names into incByFamily
// and returns true if any family name gained a new distinct person while having >= 2
// distinct people (which could alter standalone given-name disambiguation).
func (e *engine) recordAndCheckStandaloneCollision(items []*resolvedCiteItem, rule csl.DisambiguationRule) bool {
	primaryOnly := rule == csl.DisambPrimaryName || rule == csl.DisambPrimaryNameWithInitials
	collided := false
	for _, rci := range items {
		for gi, ng := range rci.nameGroups {
			if primaryOnly && gi > 0 {
				break
			}
			limit := ng.shown
			if primaryOnly && limit > 1 {
				limit = 1
			}
			for i := 0; i < limit && i < len(ng.names); i++ {
				n := ng.names[i]
				pn := parseNameParts(n)
				if pn.literal != "" || pn.given == "" {
					continue
				}
				fk := parsedNameFamilyKey(pn)
				ik := parsedNameIdentityKey(pn)
				people := e.incByFamily[fk]
				if people == nil {
					people = make(map[string]struct{}, 2)
					e.incByFamily[fk] = people
				}
				if _, known := people[ik]; !known {
					people[ik] = struct{}{}
					if len(people) > 1 {
						collided = true
					}
				}
			}
		}
	}
	return collided
}

func (e *engine) disambFor(id string) disambParams {
	d := e.itemDisamb[id]
	d.standaloneGiven = e.standaloneGiven
	d.standalonePrimaryOnly = e.standalonePrimaryOnly
	return d
}

func (e *engine) renderAllCitations() {
	for _, rc := range e.resolved {
		for _, rci := range rc.items {
			e.renderOneCiteItem(rci)
		}
	}
}

func (e *engine) renderCitationsForIDs(dirty map[string]bool) {
	if len(dirty) == 0 {
		return
	}
	for _, rc := range e.resolved {
		for _, rci := range rc.items {
			if dirty[rci.item.ID] {
				e.renderOneCiteItem(rci)
			}
		}
	}
}

func (e *engine) allocCiteNodes(src []Node) []Node {
	n := len(src)
	if n == 0 {
		return nil
	}
	start := len(e.citeNodeSlab)
	if cap(e.citeNodeSlab)-start < n {
		newCap := cap(e.citeNodeSlab) * 2
		if newCap < n+8 {
			newCap = n + 8
		}
		e.citeNodeSlab = make([]Node, 0, newCap)
		start = 0
	}
	e.citeNodeSlab = e.citeNodeSlab[:start+n]
	out := e.citeNodeSlab[start : start+n : start+n]
	copy(out, src)
	return out
}

func (e *engine) renderOneCiteItem(rci *resolvedCiteItem) {
	dis := e.disambFor(rci.item.ID)
	rci.disamb = dis

	cit := e.sc.style.Citation
	itemSC := e.sc
	activeLayout := cit.Layout
	if e.sc.hasLocalizedLayouts {
		var activeLang string
		activeLayout, activeLang = selectLayoutByLanguage(cit.Layout, cit.Layouts, rci.item, e.sc.lang)
		itemSC = e.styleContextForLang(activeLang)
	}

	ctx := &e.renderCtx
	initRenderContext(ctx, itemSC, rci.item, modeCitation)
	ctx.groupSlab = &e.citeGroupSlab
	ctx.pos = rci.pos
	ctx.citeNum = rci.citeNum
	ctx.citeLabel = rci.citeLabel
	ctx.locator = rci.citeItem.Locator
	ctx.locatorType = rci.citeItem.LocatorType
	ctx.suppressAut = rci.citeItem.SuppressAuthor
	ctx.authorOnly = rci.citeItem.AuthorOnly
	ctx.disamb = dis

	e.citeScratch = ctx.appendLayoutElements(e.citeScratch[:0], activeLayout)
	if ctx.evalErr != nil && e.err == nil {
		e.err = ctx.evalErr
	}
	var nodes []Node
	if rci.citeItem.AuthorOnly {
		nodes = extractFirstMetaNamesNodes(e.citeScratch)
	} else {
		nodes = e.allocCiteNodes(e.citeScratch)
	}
	if e.sc.hasLocalizedLayouts && itemSC != e.sc && len(nodes) > 0 {
		nodes = []Node{{Kind: NodeGroup, Children: nodes, localeQuotesIdx: e.localeQuotesIdx(itemSC)}}
	}
	rci.nodes = nodes
	rci.sc = itemSC
	rci.layout = activeLayout
	rci.nameGroups = ctx.renderedNames
	rci.checkedDis = ctx.checkedDisambiguate
	rci.suffixIdx = dis.yearSuffix

	// Compute plain text without locator/prefix/suffix/accessed only when disambiguation is active.
	if e.needsDisambiguation() {
		_, suppressAccessed := rci.item.GetDate(csl.VarAccessed)
		if rci.citeItem.Locator == "" && !rci.citeItem.SuppressAuthor && !suppressAccessed {
			rci.basePlain = e.nodesToPlainWithSC(nodes, itemSC)
		} else {
			if e.baseCtx == nil {
				e.baseCtx = &renderContext{}
			}
			baseCtx := e.baseCtx
			initRenderContext(baseCtx, itemSC, rci.item, modeCitation)
			if suppressAccessed {
				baseCtx.suppressVar(csl.VarAccessed)
			}
			baseCtx.groupSlab = &e.citeGroupSlab
			baseCtx.pos = rci.pos
			baseCtx.citeNum = rci.citeNum
			baseCtx.citeLabel = rci.citeLabel
			baseCtx.disamb = dis
			e.citeScratch = baseCtx.appendLayoutElements(e.citeScratch[:0], activeLayout)
			rci.basePlain = e.nodesToPlainWithSC(e.citeScratch, itemSC)
		}
	}

	// Record pre-citation-disambiguation basePlain (after standaloneGiven) so
	// incremental Cite() buckets all items that collide before per-citation expansion/year-suffix.
	if rci.basePlain != "" && dis.yearSuffix == 0 && dis.extraNames == 0 &&
		dis.disambiguateLevel == 0 && len(dis.givenNameExpansion) == 0 {
		rci.rawBasePlain = rci.basePlain
	}
	if cit.Collapse == csl.CollapseYear || cit.Collapse == csl.CollapseYearSuffix ||
		cit.Collapse == csl.CollapseYearSuffixRanged || cit.CiteGroupDelimiter != nil {
		rci.namesPlain = extractMetaPlain(nodes, MetaNames)
	}
	if cit.Collapse == csl.CollapseYearSuffix || cit.Collapse == csl.CollapseYearSuffixRanged ||
		cit.DisambiguateAddNames {
		rci.yearPlain = extractYearOnlyPlain(nodes)
	}
}

func (e *engine) nodesToPlainWithSC(nodes []Node, sc *styleContext) string {
	if sc == nil {
		sc = e.sc
	}
	return Rendered{
		Nodes:        nodes,
		punctInQ:     sc.punctInQuote,
		OpenQuote:    sc.openQuote,
		CloseQuote:   sc.closeQuote,
		OpenInnerQ:   sc.openInnerQ,
		CloseInnerQ:  sc.closeInnerQ,
		localeQuotes: e.localeQuotes,
	}.Plain()
}

// disambiguate executes CSL 1.0.2 disambiguation:
//  1. Author-name disambiguation across all cited items (when rule != by-cite).
//  2. Citation disambiguation: add-names -> add-givenname -> disambiguate condition -> year-suffix (in bib sort order).
//
// Returns true if any year-suffixes were assigned or changed.
func (e *engine) disambiguate() bool {
	cit := e.sc.style.Citation
	if cit == nil {
		return false
	}

	// Phase 1: Standalone author-name disambiguation (all-names, all-names-with-initials,
	// primary-name, primary-name-with-initials) across ALL cited items!
	if cit.DisambiguateAddGivenname && cit.GivennameDisambiguationRule != csl.DisambByCite {
		if dirty := e.disambiguateStandaloneNames(cit.GivennameDisambiguationRule); len(dirty) > 0 {
			e.renderCitationsForIDs(dirty)
		}
	}

	// Phase 2: Iterative citation disambiguation for ambiguous item sets.
	// Step 2a + 2b: Incremental add-names interleaved with add-givenname, with rollback on failure!
	if cit.DisambiguateAddNames || cit.DisambiguateAddGivenname {
		e.disambiguateNamesAndGivenNames(cit)
	}

	// Step 2c: Incremental <if disambiguate="true">
	// Only run if the style actually contains a disambiguate="..." conditional!
	if e.sc.usesDisambiguateCond {
		for level := 1; level <= 8; level++ {
			ambigGroups := e.findAmbiguousGroups()
			if len(ambigGroups) == 0 && (e.sc.usesPositionCond || e.sc.usesEtAlSubsequent) {
				ambigGroups = e.findSubsequentAmbiguousGroups()
			}
			if len(ambigGroups) == 0 {
				return false
			}
			var dirty map[string]bool
			for _, grp := range ambigGroups {
				for _, rci := range grp {
					if rci.checkedDis {
						d := e.itemDisamb[rci.item.ID]
						if d.disambiguateLevel < level {
							d.disambiguateLevel = level
							e.itemDisamb[rci.item.ID] = d
							if dirty == nil {
								dirty = make(map[string]bool, len(grp))
							}
							dirty[rci.item.ID] = true
						}
					}
				}
			}
			if len(dirty) == 0 {
				break
			}
			e.renderCitationsForIDs(dirty)
		}
	}

	// Step 2d: disambiguate-add-year-suffix (ordered by bibliography sort order!)
	// Also check subsequent-position ambiguity when et-al-subsequent-* is configured!
	if cit.DisambiguateAddYearSuffix {
		ambigGroups := e.findAmbiguousGroups()
		if len(ambigGroups) == 0 && e.sc.usesEtAlSubsequent {
			ambigGroups = e.findSubsequentAmbiguousGroups()
		}
		if len(ambigGroups) > 0 {
			if dirty := e.assignYearSuffixes(ambigGroups); len(dirty) > 0 {
				e.renderCitationsForIDs(dirty)
				return true
			}
		}
	}
	return false
}

// findSubsequentAmbiguousGroups renders every cited item in subsequent position (non-ibid)
// to detect collisions that occur on subsequent cites (e.g. et-al-subsequent or supra note backrefs).
func (e *engine) findSubsequentAmbiguousGroups() [][]*resolvedCiteItem {
	// Collect one representative resolvedCiteItem per distinct cited item ID.
	seen := make(map[string]*resolvedCiteItem)
	var order []string
	for _, rc := range e.resolved {
		for _, rci := range rc.items {
			if _, ok := seen[rci.item.ID]; !ok {
				seen[rci.item.ID] = rci
				order = append(order, rci.item.ID)
			}
		}
	}
	if len(order) < 2 {
		return nil
	}

	bySubPlain := make(map[string][]*resolvedCiteItem)
	var keys []string
	for _, id := range order {
		rep := seen[id]
		itemSC := e.sc
		activeLayout := e.sc.style.Citation.Layout
		if e.sc.hasLocalizedLayouts {
			var activeLang string
			activeLayout, activeLang = selectLayoutByLanguage(e.sc.style.Citation.Layout, e.sc.style.Citation.Layouts, rep.item, e.sc.lang)
			itemSC = e.styleContextForLang(activeLang)
		}
		var ctx renderContext
		initRenderContext(&ctx, itemSC, rep.item, modeCitation)
		ctx.pos = itemPosition{isSubsequent: true, firstReferenceNoteNum: 1}
		ctx.citeNum = rep.citeNum
		ctx.citeLabel = rep.citeLabel
		ctx.disamb = e.disambFor(id)
		var subBuf [16]Node
		nodes := ctx.appendLayoutElements(subBuf[:0], activeLayout)
		plain := e.nodesToPlainWithSC(nodes, itemSC)
		if plain == "" {
			continue
		}
		// Copy rep with checkedDis updated from subsequent render.
		subRep := *rep
		subRep.checkedDis = subRep.checkedDis || ctx.checkedDisambiguate
		if _, exists := bySubPlain[plain]; !exists {
			keys = append(keys, plain)
		}
		bySubPlain[plain] = append(bySubPlain[plain], &subRep)
	}

	var groups [][]*resolvedCiteItem
	for _, k := range keys {
		if len(bySubPlain[k]) > 1 {
			groups = append(groups, bySubPlain[k])
		}
	}
	return groups
}

// disambiguateNamesAndGivenNames incrementally expands et-al names and given names
// on ambiguous citation groups, rolling back extraNames for items that remain
// ambiguous after all hidden names are exhausted (per CSL 1.0.2).
func (e *engine) disambiguateNamesAndGivenNames(cit *csl.Citation) {
	// Snapshot initial extraNames so we can roll back failed expansions.
	// Track each item's "useful" extraNames (the minimum count that split it from other items).
	for round := 0; round < 20; round++ {
		ambigGroups := e.findAmbiguousGroups()
		if len(ambigGroups) == 0 {
			return
		}
		changed := false

		// First try given-name expansion on currently visible colliding names in each ambiguous group.
		if cit.DisambiguateAddGivenname {
			var dirty map[string]bool
			for _, grp := range ambigGroups {
				if e.tryAddGivenNamesInGroup(grp, cit.GivennameDisambiguationRule) {
					changed = true
					if dirty == nil {
						dirty = make(map[string]bool, len(grp))
					}
					for _, rci := range grp {
						dirty[rci.item.ID] = true
					}
				}
			}
			if changed {
				e.renderCitationsForIDs(dirty)
				continue
			}
		}

		// Next try adding ONE more name to truncated items in each ambiguous group.
		if cit.DisambiguateAddNames {
			var dirty map[string]bool
			for _, grp := range ambigGroups {
				if e.tryAddNames(grp) {
					changed = true
					if dirty == nil {
						dirty = make(map[string]bool, len(grp))
					}
					for _, rci := range grp {
						dirty[rci.item.ID] = true
					}
				}
			}
			if changed {
				e.renderCitationsForIDs(dirty)
				// Re-run standalone name disambiguation if new colliding names were revealed.
				if cit.DisambiguateAddGivenname && cit.GivennameDisambiguationRule != csl.DisambByCite {
					if sDirty := e.disambiguateStandaloneNames(cit.GivennameDisambiguationRule); len(sDirty) > 0 {
						e.renderCitationsForIDs(sDirty)
					}
				}
				continue
			}
		}

		if !changed {
			break
		}
	}

	// Rollback pass: for any items that STILL remain in an ambiguous group,
	// test reducing their extraNames back down to the minimum value that does NOT
	// share the same visible author prefix (and year) with any item OUTSIDE their
	// remaining ambiguous group! (Per CSL 1.0.2 Andrea examples.)
	if cit.DisambiguateAddNames {
		stillAmbig := e.findAmbiguousGroups()
		if len(stillAmbig) > 0 {
			for _, grp := range stillAmbig {
				grpIDs := make(map[string]bool, len(grp))
				for _, rci := range grp {
					grpIDs[rci.item.ID] = true
				}
				maxCur := 0
				for _, rci := range grp {
					if cur := e.itemDisamb[rci.item.ID].extraNames; cur > maxCur {
						maxCur = cur
					}
				}
				if maxCur == 0 {
					continue
				}
				// Find the minimum extraNames needed so grp's primary name prefix differs
				// from every item outside grp that shares the same year (and non-author base).
				bestExtra := 0
				rep := grp[0]
				if len(rep.nameGroups) > 0 {
					repNG := rep.nameGroups[0]
					for _, rc := range e.resolved {
						for _, other := range rc.items {
							if grpIDs[other.item.ID] || len(other.nameGroups) == 0 {
								continue
							}
							if other.yearPlain != rep.yearPlain {
								continue
							}
							otherNG := other.nameGroups[0]
							// Count how many leading names match identically between rep and other.
							matchLen := 0
							for matchLen < len(repNG.names) && matchLen < len(otherNG.names) {
								if !sameDisambName(repNG.names[matchLen], otherNG.names[matchLen], cit.DisambiguateAddGivenname) {
									break
								}
								matchLen++
							}
							if matchLen >= repNG.useFirst && repNG.useFirst > 0 {
								if matchLen < len(repNG.names) || matchLen < len(otherNG.names) {
									// If other ends right at matchLen while rep has more names (so rep has "et al."),
									// showing matchLen names + "et al." already distinguishes rep from other!
									var needed int
									if matchLen == len(otherNG.names) && len(repNG.names) > matchLen {
										needed = matchLen - repNG.useFirst
									} else {
										needed = matchLen + 1 - repNG.useFirst
									}
									if needed > bestExtra {
										bestExtra = needed
									}
								}
							}
						}
					}
				}
				if bestExtra > maxCur {
					bestExtra = maxCur
				}
				for id := range grpIDs {
					d := e.itemDisamb[id]
					d.extraNames = bestExtra
					e.itemDisamb[id] = d
				}
			}
			dirty := make(map[string]bool)
			for _, grp := range stillAmbig {
				for _, rci := range grp {
					dirty[rci.item.ID] = true
				}
			}
			e.renderCitationsForIDs(dirty)
		}
	}
}

func disambFirstNameKey(n csl.Name, allowGiven bool) string {
	if allowGiven {
		return nameIdentityKey(n)
	}
	return nameFamilyKey(n)
}

func sameDisambName(a, b csl.Name, allowGiven bool) bool {
	if allowGiven {
		return nameIdentityKey(a) == nameIdentityKey(b)
	}
	return nameFamilyKey(a) == nameFamilyKey(b)
}

// disambiguateStandaloneNames resolves colliding author names across ALL cited items
// even when their citations are not ambiguous (e.g. different publication years).
// Returns the set of item IDs affected by new expansions.
func (e *engine) disambiguateStandaloneNames(rule csl.DisambiguationRule) map[string]bool {
	primaryOnly := rule == csl.DisambPrimaryName || rule == csl.DisambPrimaryNameWithInitials
	withInitialsOnly := rule == csl.DisambAllNamesWithInitials || rule == csl.DisambPrimaryNameWithInitials
	maxLevel := 2
	if withInitialsOnly {
		maxLevel = 1
	}

	// Collect all visible persons grouped by family key, and record which item IDs reference each identity key.
	byFamily := make(map[string]map[string]csl.Name) // familyKey -> identityKey -> Name
	itemsByPerson := make(map[string][]string)       // identityKey -> item IDs
	for _, rc := range e.resolved {
		for _, rci := range rc.items {
			for gi, ng := range rci.nameGroups {
				if primaryOnly && gi > 0 {
					break
				}
				limit := ng.shown
				if primaryOnly && limit > 1 {
					limit = 1
				}
				for i := 0; i < limit && i < len(ng.names); i++ {
					n := ng.names[i]
					pn := parseNameParts(n)
					if pn.literal != "" || pn.given == "" {
						continue
					}
					fk := parsedNameFamilyKey(pn)
					ik := parsedNameIdentityKey(pn)
					if byFamily[fk] == nil {
						byFamily[fk] = make(map[string]csl.Name)
					}
					byFamily[fk][ik] = n
					itemsByPerson[ik] = append(itemsByPerson[ik], rci.item.ID)
				}
			}
		}
	}

	var dirty map[string]bool
	// Resolve style's effective citation initialize-with to test whether initials distinguish colliding people.
	citOpts := e.sc.style.NameOptions
	if e.sc.style.Citation != nil {
		citOpts = citOpts.Merge(e.sc.style.Citation.NameOptions)
	}
	initWith := ". "
	if citOpts.InitializeWith != nil {
		initWith = *citOpts.InitializeWith
	}

	for _, people := range byFamily {
		if len(people) <= 1 {
			continue
		}
		// Multiple distinct people share this family name!
		// First check if initials distinguish them; if two still share identical initials and maxLevel == 2,
		// escalate those colliding ones to level 2 (full given name).
		byInitial := make(map[string][]string) // initialStr -> []identityKey
		for ik, n := range people {
			pn := parseNameParts(n)
			initStr := formatInitials(pn.given, initWith, true, e.sc.style.InitializeWithHyphen)
			byInitial[strings.ToLower(initStr)] = append(byInitial[strings.ToLower(initStr)], ik)
		}
		for ik := range people {
			pn := parseNameParts(people[ik])
			initStr := strings.ToLower(formatInitials(pn.given, initWith, true, e.sc.style.InitializeWithHyphen))
			level := 1
			if len(byInitial[initStr]) > 1 {
				if maxLevel >= 2 {
					level = 2
				} else {
					// Under *-with-initials, if all colliding people share the SAME initial,
					// adding initials does not distinguish them — do NOT expand!
					if len(byInitial) == 1 {
						continue
					}
					// If this specific person shares initials with another colliding person, skip expanding it.
					continue
				}
			}
			if e.standaloneGiven == nil {
				e.standaloneGiven = make(map[string]int)
			}
			if primaryOnly {
				e.standalonePrimaryOnly = true
			}
			if e.standaloneGiven[ik] < level {
				e.standaloneGiven[ik] = level
				if dirty == nil {
					dirty = make(map[string]bool)
				}
				for _, id := range itemsByPerson[ik] {
					dirty[id] = true
				}
			}
		}
	}
	return dirty
}

func (e *engine) findAmbiguousGroups() [][]*resolvedCiteItem {
	// Group citation items by their rendered basePlain (excluding ibid/suppress-author/empty).
	total := 0
	for _, rc := range e.resolved {
		total += len(rc.items)
	}
	byPlain := make(map[string][]*resolvedCiteItem, total)
	keys := make([]string, 0, total)
	for _, rc := range e.resolved {
		for _, rci := range rc.items {
			if rci.basePlain == "" || rci.pos.isIbid || rci.pos.isIbidWithLocator || rci.citeItem.SuppressAuthor {
				continue
			}
			list, exists := byPlain[rci.basePlain]
			if !exists {
				keys = append(keys, rci.basePlain)
			}
			byPlain[rci.basePlain] = append(list, rci)
		}
	}

	var groups [][]*resolvedCiteItem
	for _, k := range keys {
		list := byPlain[k]
		if len(list) <= 1 {
			continue
		}
		if len(list) == 2 {
			if list[0].item.ID != list[1].item.ID {
				groups = append(groups, list)
			}
			continue
		}
		// Check whether at least 2 distinct item IDs share this rendered citation.
		seenIDs := make(map[string]bool, len(list))
		unique := make([]*resolvedCiteItem, 0, len(list))
		for _, rci := range list {
			if !seenIDs[rci.item.ID] {
				seenIDs[rci.item.ID] = true
				unique = append(unique, rci)
			}
		}
		if len(unique) > 1 {
			groups = append(groups, unique)
		}
	}
	return groups
}

func (e *engine) tryAddNames(grp []*resolvedCiteItem) bool {
	changed := false
	for _, rci := range grp {
		for _, ng := range rci.nameGroups {
			if ng.truncated && ng.shown < len(ng.names) {
				d := e.itemDisamb[rci.item.ID]
				d.extraNames++
				e.itemDisamb[rci.item.ID] = d
				changed = true
				break
			}
		}
	}
	return changed
}

func (e *engine) tryAddGivenNamesInGroup(grp []*resolvedCiteItem, rule csl.DisambiguationRule) bool {
	primaryOnly := rule == csl.DisambPrimaryName || rule == csl.DisambPrimaryNameWithInitials
	withInitialsOnly := rule == csl.DisambAllNamesWithInitials || rule == csl.DisambPrimaryNameWithInitials
	maxLevel := 2
	if withInitialsOnly {
		maxLevel = 1
	}

	// Collect all visible names in this ambiguous group by family key.
	byFamily := make(map[string]map[string]csl.Name)
	for _, rci := range grp {
		for gi, ng := range rci.nameGroups {
			if primaryOnly && gi > 0 {
				break
			}
			limit := ng.shown
			if primaryOnly && limit > 1 {
				limit = 1
			}
			for i := 0; i < limit && i < len(ng.names); i++ {
				n := ng.names[i]
				pn := parseNameParts(n)
				if pn.literal != "" || pn.given == "" {
					continue
				}
				fk := parsedNameFamilyKey(pn)
				ik := parsedNameIdentityKey(pn)
				if byFamily[fk] == nil {
					byFamily[fk] = make(map[string]csl.Name)
				}
				byFamily[fk][ik] = n
			}
		}
	}

	citOpts := e.sc.style.NameOptions
	if e.sc.style.Citation != nil {
		citOpts = citOpts.Merge(e.sc.style.Citation.NameOptions)
	}
	initWith := ". "
	if citOpts.InitializeWith != nil {
		initWith = *citOpts.InitializeWith
	}

	changed := false
	for _, people := range byFamily {
		if len(people) <= 1 {
			continue
		}
		byInitial := make(map[string][]string)
		for ik, n := range people {
			pn := parseNameParts(n)
			initStr := strings.ToLower(formatInitials(pn.given, initWith, true, e.sc.style.InitializeWithHyphen))
			byInitial[initStr] = append(byInitial[initStr], ik)
		}
		for _, rci := range grp {
			d := e.itemDisamb[rci.item.ID]
			if d.givenNameExpansion == nil {
				d.givenNameExpansion = make(map[string]int)
			}
			if primaryOnly {
				d.primaryOnly = true
			}
			for ik, n := range people {
				cur := d.givenNameExpansion[ik]
				if sCur := e.standaloneGiven[ik]; sCur > cur {
					cur = sCur
				}
				if withInitialsOnly {
					pn := parseNameParts(n)
					initStr := strings.ToLower(formatInitials(pn.given, initWith, true, e.sc.style.InitializeWithHyphen))
					if len(byInitial[initStr]) > 1 {
						continue
					}
				}
				if cur < maxLevel {
					d.givenNameExpansion[ik] = cur + 1
					e.itemDisamb[rci.item.ID] = d
					changed = true
				}
			}
		}
	}
	return changed
}

func (e *engine) assignYearSuffixes(ambigGroups [][]*resolvedCiteItem) map[string]bool {
	// Build rank map from bibliography order so year-suffixes a, b, c follow bibliography sort order.
	// When bibOrder sorting was deferred (bibOrderDirty), sort each colliding subgroup in
	// citedOrder first and then by bibliography sort keys, producing the exact same relative order.
	var bibRank map[string]int
	var citedRank map[string]int
	var bibSort *csl.Sort
	if !e.bibOrderDirty {
		bibRank = make(map[string]int, len(e.bibOrder))
		for i, id := range e.bibOrder {
			bibRank[id] = i
		}
	} else {
		citedRank = make(map[string]int, len(e.citedOrder))
		for i, id := range e.citedOrder {
			citedRank[id] = i
		}
		if e.sc.style.Bibliography != nil && e.sc.style.Bibliography.Sort != nil && len(e.sc.style.Bibliography.Sort.Keys) > 0 {
			bibSort = e.sc.style.Bibliography.Sort
		}
	}

	var dirty map[string]bool
	for _, grp := range ambigGroups {
		var orderedIDs []string
		if bibRank != nil {
			sorted := append([]*resolvedCiteItem(nil), grp...)
			sort.SliceStable(sorted, func(i, j int) bool {
				return bibRank[sorted[i].item.ID] < bibRank[sorted[j].item.ID]
			})
			orderedIDs = make([]string, len(sorted))
			for i, rci := range sorted {
				orderedIDs[i] = rci.item.ID
			}
		} else {
			orderedIDs = make([]string, len(grp))
			for i, rci := range grp {
				orderedIDs[i] = rci.item.ID
			}
			sort.SliceStable(orderedIDs, func(i, j int) bool {
				return citedRank[orderedIDs[i]] < citedRank[orderedIDs[j]]
			})
			if bibSort != nil {
				orderedIDs = e.sortItemIDs(orderedIDs, bibSort)
			}
		}
		// Assign suffixes 1, 2, 3, ... to items in bibliography order.
		idx := 1
		for _, id := range orderedIDs {
			// Assign year-suffix even for no-date items when disambiguate-add-year-suffix is active.
			d := e.itemDisamb[id]
			if d.yearSuffix != idx {
				d.yearSuffix = idx
				e.itemDisamb[id] = d
				if dirty == nil {
					dirty = make(map[string]bool, len(orderedIDs))
				}
				dirty[id] = true
			}
			idx++
		}
	}
	return dirty
}

// buildClusterOutput builds the final Rendered output for cluster index ci,
// applying citation collapsing, per-item prefix/suffix, and layout prefix/suffix/delimiter.
func (e *engine) buildClusterOutput(ci int) Rendered {
	rc := e.resolved[ci]
	cit := e.sc.style.Citation
	layout := cit.Layout
	firstLayout := layout
	clusterSC := e.sc
	if e.sc.hasLocalizedLayouts && len(rc.items) > 0 {
		if rc.items[0].layout != nil {
			firstLayout = rc.items[0].layout
		}
		if rc.items[0].sc != nil {
			sameSC := true
			for _, rci := range rc.items[1:] {
				if rci.sc != rc.items[0].sc {
					sameSC = false
					break
				}
			}
			if sameSC {
				clusterSC = rc.items[0].sc
			}
		}
	}

	// Per CSL 1.0.2 (Cite Grouping): when collapse (author-year) or cite-group-delimiter
	// is set, group cites with identical rendered names together preserving first appearance.
	if cit.Collapse == csl.CollapseYear || cit.Collapse == csl.CollapseYearSuffix ||
		cit.Collapse == csl.CollapseYearSuffixRanged || cit.CiteGroupDelimiter != nil {
		rc = groupClusterByAuthor(rc)
		if e.sc.hasLocalizedLayouts && len(rc.items) > 0 {
			if rc.items[0].layout != nil {
				firstLayout = rc.items[0].layout
			}
		}
	}

	var nodes []Node
	switch cit.Collapse {
	case csl.CollapseCitationNumber:
		nodes = e.buildCollapsedCitationNumber(rc, firstLayout)
	case csl.CollapseYear, csl.CollapseYearSuffix, csl.CollapseYearSuffixRanged:
		nodes = e.buildCollapsedAuthorYear(rc, firstLayout, cit)
	default:
		if cit.CiteGroupDelimiter != nil {
			nodes = e.buildCiteGroupedCluster(rc, firstLayout, *cit.CiteGroupDelimiter)
		} else {
			nodes = e.buildUncollapsedCluster(rc, firstLayout)
		}
	}

	// Auto-capitalize note-initial CSL term (e.g. <text term="ibid"/>) before outer
	// layout affixes such as "(".
	if e.sc.style.Class == csl.ClassNote && len(nodes) > 0 && !hasAlnum(firstLayout.Affixes.Prefix) {
		capitalizeFirstTermNode(nodes)
	}

	// Wrap with layout affixes and formatting (layout formatting applies to layout affixes too!).
	// Omit layout prefix/suffix (e.g., outer parentheses) when every item in the cluster is AuthorOnly.
	allAuthorOnly := len(rc.items) > 0
	for _, rci := range rc.items {
		if !rci.citeItem.AuthorOnly {
			allAuthorOnly = false
			break
		}
	}
	var finalNodes []Node
	if !nodesEmpty(nodes) {
		var inner []Node
		if !allAuthorOnly && firstLayout.Affixes.Prefix != "" {
			inner = append(inner, Node{Kind: NodeText, Text: firstLayout.Affixes.Prefix, fromAffix: true, Meta: MetaPrefix})
		}
		inner = append(inner, nodes...)
		if !allAuthorOnly && firstLayout.Affixes.Suffix != "" {
			inner = append(inner, Node{Kind: NodeText, Text: firstLayout.Affixes.Suffix, fromAffix: true, Meta: MetaSuffix})
		}
		if !firstLayout.Formatting.IsEmpty() {
			finalNodes = []Node{{Kind: NodeGroup, Children: inner, Formatting: firstLayout.Formatting}}
		} else {
			finalNodes = inner
		}
	}

	return Rendered{
		Nodes:        finalNodes,
		punctInQ:     clusterSC.punctInQuote,
		OpenQuote:    clusterSC.openQuote,
		CloseQuote:   clusterSC.closeQuote,
		OpenInnerQ:   clusterSC.openInnerQ,
		CloseInnerQ:  clusterSC.closeInnerQ,
		localeQuotes: e.localeQuotes,
	}
}

// buildClusterWithItems returns both the combined cluster Rendered output and
// each CiteItem rendered individually with the cluster's resolved numbering,
// disambiguation, and position state.
func (e *engine) buildClusterWithItems(ci int) ClusterOutput {
	combined := e.buildClusterOutput(ci)
	rc := e.resolved[ci]
	defaultLayout := e.sc.style.Citation.Layout

	items := make([]CiteItemOutput, 0, len(rc.items))
	for _, rci := range rc.items {
		itemLayout := defaultLayout
		itemSC := e.sc
		if e.sc.hasLocalizedLayouts {
			if rci.layout != nil {
				itemLayout = rci.layout
			}
			if rci.sc != nil {
				itemSC = rci.sc
			}
		}
		nodes := e.wrapCiteItemAffixes(rci, cloneNodes(rci.nodes))
		if e.sc.style.Class == csl.ClassNote && itemLayout.Affixes.Prefix == "" && len(nodes) > 0 {
			capitalizeFirstTermNode(nodes)
		}
		var finalNodes []Node
		if !nodesEmpty(nodes) {
			var inner []Node
			if !rci.citeItem.AuthorOnly && itemLayout.Affixes.Prefix != "" {
				inner = append(inner, Node{Kind: NodeText, Text: itemLayout.Affixes.Prefix, fromAffix: true, Meta: MetaPrefix})
			}
			inner = append(inner, nodes...)
			if !rci.citeItem.AuthorOnly && itemLayout.Affixes.Suffix != "" {
				inner = append(inner, Node{Kind: NodeText, Text: itemLayout.Affixes.Suffix, fromAffix: true, Meta: MetaSuffix})
			}
			if !itemLayout.Formatting.IsEmpty() {
				finalNodes = []Node{{Kind: NodeGroup, Children: inner, Formatting: itemLayout.Formatting}}
			} else {
				finalNodes = inner
			}
		}
		items = append(items, CiteItemOutput{
			ID: rci.citeItem.ID,
			Rendered: Rendered{
				Nodes:        finalNodes,
				punctInQ:     itemSC.punctInQuote,
				OpenQuote:    itemSC.openQuote,
				CloseQuote:   itemSC.closeQuote,
				OpenInnerQ:   itemSC.openInnerQ,
				CloseInnerQ:  itemSC.closeInnerQ,
				localeQuotes: e.localeQuotes,
			},
		})
	}

	return ClusterOutput{
		Rendered: combined,
		Items:    items,
	}
}

func (e *engine) wrapCiteItemAffixes(rci *resolvedCiteItem, inner []Node) []Node {
	var out []Node
	prefixEndsSentence := false
	if rci.citeItem.Prefix != "" {
		p := rci.citeItem.Prefix
		out = append(out, parseRichText(p)...)
		trimP := strings.TrimRight(p, " \u00a0\"”’'")
		// Only treat trailing '.' as sentence end if prefix has >= 2 words (not a single-word abbreviation like "Nocapsafter." or "Cf.").
		if strings.HasSuffix(trimP, "?") || strings.HasSuffix(trimP, "!") ||
			(strings.HasSuffix(trimP, ".") && strings.Contains(strings.TrimSpace(trimP), " ")) {
			prefixEndsSentence = true
		}
		if !strings.HasSuffix(p, " ") && !strings.HasSuffix(p, "\u00a0") && !nodesEmpty(inner) {
			out = append(out, Node{Kind: NodeText, Text: " ", fromAffix: true})
		}
	}
	if prefixEndsSentence && len(inner) > 0 {
		cloned := cloneNodes(inner)
		capitalizeFirstTermNode(cloned)
		out = append(out, cloned...)
	} else {
		out = append(out, inner...)
	}
	if rci.citeItem.Suffix != "" {
		s := rci.citeItem.Suffix
		if !nodesEmpty(inner) && len(s) > 0 && s[0] != ' ' && s[0] != ',' && s[0] != '.' && s[0] != ';' && s[0] != ':' && s[0] != '!' && s[0] != '?' {
			out = append(out, Node{Kind: NodeText, Text: " ", fromAffix: true})
		}
		out = append(out, parseRichText(s)...)
	}
	return out
}

func groupClusterByAuthor(rc *resolvedCluster) *resolvedCluster {
	if len(rc.items) <= 2 {
		return rc
	}
	// Stable cite-grouping: pull later items with the same namesPlain adjacent to the
	// first group with that namesPlain.
	var grouped []*resolvedCiteItem
	used := make([]bool, len(rc.items))
	for i := 0; i < len(rc.items); i++ {
		if used[i] {
			continue
		}
		used[i] = true
		grouped = append(grouped, rc.items[i])
		key := rc.items[i].namesPlain
		if key == "" {
			continue
		}
		for j := i + 1; j < len(rc.items); j++ {
			if !used[j] && rc.items[j].namesPlain == key {
				used[j] = true
				grouped = append(grouped, rc.items[j])
			}
		}
	}
	return &resolvedCluster{cluster: rc.cluster, items: grouped}
}

func (e *engine) buildCiteGroupedCluster(rc *resolvedCluster, layout *csl.Layout, groupDelim string) []Node {
	var out []Node
	for i, rci := range rc.items {
		itemNodes := e.wrapCiteItemAffixes(rci, rci.nodes)
		if nodesEmpty(itemNodes) {
			continue
		}
		if len(out) > 0 {
			sep := layout.Delimiter
			if e.sc.hasLocalizedLayouts && i > 0 && rc.items[i-1].layout != nil {
				sep = rc.items[i-1].layout.Delimiter
			}
			if i > 0 && rci.namesPlain != "" && rci.namesPlain == rc.items[i-1].namesPlain {
				sep = groupDelim
			}
			if sep != "" {
				out = append(out, Node{Kind: NodeText, Text: sep, fromAffix: true, Meta: MetaDelimiter})
			}
		}
		out = append(out, itemNodes...)
	}
	return out
}

func cloneNodes(ns []Node) []Node {
	if len(ns) == 0 {
		return nil
	}
	out := make([]Node, len(ns))
	for i, n := range ns {
		out[i] = n
		if len(n.Children) > 0 {
			out[i].Children = cloneNodes(n.Children)
		}
	}
	return out
}

func capitalizeFirstTermNode(nodes []Node) bool {
	for i := range nodes {
		if nodes[i].Kind == NodeGroup {
			if capitalizeFirstTermNode(nodes[i].Children) {
				return true
			}
			continue
		}
		if nodes[i].Text == "" {
			continue
		}
		// Only auto-capitalize leading <text term="..."/> nodes (not author particles, labels, or literal values!).
		if nodes[i].Meta == MetaTerm {
			out, changed := capitalizeFirstWord(nodes[i].Text)
			if changed {
				nodes[i].Text = out
			}
		}
		return true
	}
	return false
}

func (e *engine) buildUncollapsedCluster(rc *resolvedCluster, layout *csl.Layout) []Node {
	var out []Node
	prevEndedWithComma := false
	prevDelim := layout.Delimiter
	for _, rci := range rc.items {
		itemNodes := e.wrapCiteItemAffixes(rci, rci.nodes)
		if nodesEmpty(itemNodes) {
			continue
		}
		if len(out) > 0 && prevDelim != "" {
			p := rci.citeItem.Prefix
			if p != "" && (p[0] == ',' || p[0] == ';' || p[0] == ':' || p[0] == '.') {
				// Prefix starts with punctuation (e.g. ", and "): replaces layout delimiter.
			} else if prevEndedWithComma {
				// Previous item's suffix ended with comma: emit space instead of "; ".
				out = append(out, Node{Kind: NodeText, Text: " ", fromAffix: true, Meta: MetaDelimiter})
			} else {
				out = append(out, Node{Kind: NodeText, Text: prevDelim, fromAffix: true, Meta: MetaDelimiter})
			}
		}
		out = append(out, itemNodes...)
		s := strings.TrimRight(rci.citeItem.Suffix, " ")
		prevEndedWithComma = strings.HasSuffix(s, ",")
		if e.sc.hasLocalizedLayouts && rci.layout != nil {
			prevDelim = rci.layout.Delimiter
		} else {
			prevDelim = layout.Delimiter
		}
	}
	return out
}

func (e *engine) buildCollapsedCitationNumber(rc *resolvedCluster, layout *csl.Layout) []Node {
	delim := layout.Delimiter
	if delim == "" {
		delim = ", "
	}
	afterCollapseDelim := delim
	if e.sc.style.Citation != nil && e.sc.style.Citation.AfterCollapseDelimiter != nil {
		afterCollapseDelim = *e.sc.style.Citation.AfterCollapseDelimiter
	}
	rangeDelim := e.sc.citationRangeDelim
	if rangeDelim == "" {
		rangeDelim = "–"
	}

	canCollapse := func(rci *resolvedCiteItem) bool {
		return rci.citeNum > 0 && rci.citeItem.Prefix == "" && rci.citeItem.Suffix == "" && rci.citeItem.Locator == ""
	}

	var out []Node
	prevCollapsed := false
	i := 0
	for i < len(rc.items) {
		var seg []Node
		collapsed := false
		if !canCollapse(rc.items[i]) {
			seg = e.wrapCiteItemAffixes(rc.items[i], rc.items[i].nodes)
			i++
		} else {
			// Find consecutive +1 run.
			j := i + 1
			for j < len(rc.items) && canCollapse(rc.items[j]) && rc.items[j].citeNum == rc.items[j-1].citeNum+1 {
				j++
			}
			runLen := j - i
			if runLen >= 3 {
				seg = append(seg, rc.items[i].nodes...)
				seg = append(seg, Node{Kind: NodeText, Text: rangeDelim, fromAffix: true})
				seg = append(seg, rc.items[j-1].nodes...)
				collapsed = true
				i = j
			} else {
				seg = rc.items[i].nodes
				i++
			}
		}
		if nodesEmpty(seg) {
			continue
		}
		if len(out) > 0 {
			sep := delim
			if prevCollapsed {
				sep = afterCollapseDelim
			}
			out = append(out, Node{Kind: NodeText, Text: sep, fromAffix: true, Meta: MetaDelimiter})
		}
		out = append(out, seg...)
		prevCollapsed = collapsed
	}
	return out
}

func (e *engine) buildCollapsedAuthorYear(rc *resolvedCluster, layout *csl.Layout, cit *csl.Citation) []Node {
	layoutDelim := layout.Delimiter
	// Per CSL 1.0.2 (Cite Grouping) and citeproc-js: cite-group-delimiter defaults
	// to ", " for in-text styles; for note-class styles without an explicit
	// cite-group-delimiter, fall back to layout/@delimiter when present.
	citeGroupDelim := ", "
	if cit.CiteGroupDelimiter != nil {
		citeGroupDelim = *cit.CiteGroupDelimiter
	} else if e.sc.style.Class == csl.ClassNote && layoutDelim != "" {
		citeGroupDelim = layoutDelim
	}
	// Per CSL 1.0.2 (Cite Collapsing): after-collapse-delimiter defaults to
	// the delimiter set on cs:layout in cs:citation.
	afterCollapseDelim := layoutDelim
	if cit.AfterCollapseDelimiter != nil {
		afterCollapseDelim = *cit.AfterCollapseDelimiter
	}
	// Follow citeproc-js/upstream CSL test-suite behavior: when year-suffix-delimiter
	// is omitted, fall back to cite-group-delimiter (if set) before layout delimiter.
	// This avoids broken output like "(Smith 2020a; b)" in styles such as Springer Basic.
	yearSuffixDelim := layoutDelim
	if cit.YearSuffixDelimiter != nil {
		yearSuffixDelim = *cit.YearSuffixDelimiter
	} else if cit.CiteGroupDelimiter != nil {
		yearSuffixDelim = *cit.CiteGroupDelimiter
	}

	canGroup := func(a, b *resolvedCiteItem) bool {
		if a.citeItem.Suffix != "" || b.citeItem.Prefix != "" || a.citeItem.SuppressAuthor || b.citeItem.SuppressAuthor {
			return false
		}
		if a.namesPlain != "" && a.namesPlain == b.namesPlain {
			// Do not collapse two undated works that both leave no text after stripping the author.
			if nodesEmpty(stripLeadingNamesNodes(a.nodes)) && nodesEmpty(stripLeadingNamesNodes(b.nodes)) {
				return false
			}
			return true
		}
		// Allow year-suffix collapsing for authorless items sharing the same year (e.g. "(1965a,b)").
		if (cit.Collapse == csl.CollapseYearSuffix || cit.Collapse == csl.CollapseYearSuffixRanged) &&
			a.namesPlain == "" && b.namesPlain == "" && a.yearPlain != "" && a.yearPlain == b.yearPlain && a.suffixIdx > 0 && b.suffixIdx > 0 {
			return true
		}
		return false
	}

	var out []Node
	prevCollapsed := false
	i := 0
	for i < len(rc.items) {
		j := i + 1
		for j < len(rc.items) && canGroup(rc.items[j-1], rc.items[j]) {
			j++
		}
		group := rc.items[i:j]

		var seg []Node
		collapsed := false
		if len(group) == 1 {
			seg = e.wrapCiteItemAffixes(group[0], group[0].nodes)
		} else {
			seg = e.renderCollapsedAuthorGroup(group, cit.Collapse, citeGroupDelim, yearSuffixDelim, afterCollapseDelim)
			collapsed = true
		}
		i = j
		if nodesEmpty(seg) {
			continue
		}
		if len(out) > 0 {
			sep := layoutDelim
			if prevCollapsed && afterCollapseDelim != "" {
				sep = afterCollapseDelim
			}
			if sep != "" {
				out = append(out, Node{Kind: NodeText, Text: sep, fromAffix: true, Meta: MetaDelimiter})
			}
		}
		out = append(out, seg...)
		prevCollapsed = collapsed
	}
	return out
}

func (e *engine) renderCollapsedAuthorGroup(group []*resolvedCiteItem, mode csl.Collapse, groupDelim, suffixDelim, afterCollapseDelim string) []Node {
	var out []Node
	out = append(out, e.wrapCiteItemAffixes(group[0], group[0].nodes)...)

	if mode == csl.CollapseYear {
		for k := 1; k < len(group); k++ {
			stripped := stripLeadingNamesNodes(group[k].nodes)
			if nodesEmpty(stripped) {
				continue
			}
			sep := groupDelim
			if group[k-1].hasLocator && afterCollapseDelim != "" {
				sep = afterCollapseDelim
			}
			out = append(out, Node{Kind: NodeText, Text: sep, fromAffix: true, Meta: MetaDelimiter})
			out = append(out, e.wrapCiteItemAffixes(group[k], stripped)...)
		}
		return out
	}

	k := 1
	suffixRun := false
	prevYear := group[0].yearPlain
	prevSuffix := group[0].suffixIdx
	rangeDelim := e.sc.citationRangeDelim
	if rangeDelim == "" {
		rangeDelim = "–"
	}

	for k < len(group) {
		cur := group[k]
		if cur.yearPlain != "" && cur.yearPlain == prevYear && cur.suffixIdx > 0 && prevSuffix > 0 &&
			!group[k-1].hasLocator && !cur.hasLocator && cur.citeItem.Suffix == "" {
			if mode == csl.CollapseYearSuffixRanged && cur.suffixIdx == prevSuffix+1 {
				end := k
				for end+1 < len(group) &&
					group[end+1].yearPlain == prevYear &&
					group[end+1].suffixIdx == group[end].suffixIdx+1 &&
					!group[end+1].hasLocator &&
					group[end+1].citeItem.Suffix == "" {
					end++
				}
				if end-k+2 >= 3 {
					out = append(out, Node{Kind: NodeText, Text: rangeDelim, fromAffix: true})
					out = append(out, Node{Kind: NodeText, Text: formatYearSuffix(group[end].suffixIdx), Meta: MetaYearSuffix})
					prevSuffix = group[end].suffixIdx
					suffixRun = true
					k = end + 1
					continue
				}
			}
			out = append(out, Node{Kind: NodeText, Text: suffixDelim, fromAffix: true, Meta: MetaDelimiter})
			out = append(out, Node{Kind: NodeText, Text: formatYearSuffix(cur.suffixIdx), Meta: MetaYearSuffix})
			prevSuffix = cur.suffixIdx
			suffixRun = true
			k++
			continue
		}

		stripped := stripLeadingNamesNodes(cur.nodes)
		if !nodesEmpty(stripped) {
			sep := groupDelim
			if (group[k-1].hasLocator || suffixRun) && afterCollapseDelim != "" {
				sep = afterCollapseDelim
			}
			suffixRun = false
			out = append(out, Node{Kind: NodeText, Text: sep, fromAffix: true, Meta: MetaDelimiter})
			out = append(out, e.wrapCiteItemAffixes(cur, stripped)...)
		}
		prevYear = cur.yearPlain
		prevSuffix = cur.suffixIdx
		k++
	}
	return out
}

// buildBibliography renders all bibliography entries in bibOrder with
// subsequent-author-substitute applied.
func (e *engine) buildBibliography() Bibliography {
	bibStyle := e.sc.style.Bibliography
	if bibStyle == nil || bibStyle.Layout == nil {
		return Bibliography{}
	}
	if e.bibOrderDirty {
		bibIDs := make([]string, 0, len(e.citedOrder)+len(e.uncitedOrder))
		bibIDs = append(bibIDs, e.citedOrder...)
		for _, id := range e.uncitedOrder {
			if _, exists := e.itemsByID[id]; !exists {
				continue
			}
			if !e.citedSet[id] {
				bibIDs = append(bibIDs, id)
			}
		}
		if bibStyle.Sort != nil && len(bibStyle.Sort.Keys) > 0 {
			e.bibOrder = e.sortItemIDs(bibIDs, bibStyle.Sort)
		} else {
			e.bibOrder = bibIDs
		}
		e.bibOrderDirty = false
	}

	bib := Bibliography{
		Entries:          make([]BibliographyEntry, 0, len(e.bibOrder)),
		SecondFieldAlign: bibStyle.SecondFieldAlign,
		HangingIndent:    bibStyle.HangingIndent,
		LineSpacing:      bibStyle.LineSpacing,
		EntrySpacing:     bibStyle.EntrySpacing,
	}

	hasSubAuthor := bibStyle.SubsequentAuthorSubstitute != nil
	hasPrefix := bibStyle.Layout.Affixes.Prefix != ""
	hasSuffix := bibStyle.Layout.Affixes.Suffix != ""
	hasLayoutFmt := !bibStyle.Layout.Formatting.IsEmpty()

	var prevNames []csl.Name
	var prevTrunc bool
	var prevNamesPlain string
	var bibRC renderContext
	bibScratch := make([]Node, 0, 48)
	bibNodeSlab := make([]Node, 0, len(e.bibOrder)*10)
	bibGroupSlab := make([]Node, 0, len(e.bibOrder)*8)
	allocBibNodes := func(src []Node) []Node {
		n := len(src)
		if n == 0 {
			return nil
		}
		start := len(bibNodeSlab)
		if cap(bibNodeSlab)-start < n {
			newCap := cap(bibNodeSlab) * 2
			if newCap < n+64 {
				newCap = n + 64
			}
			bibNodeSlab = make([]Node, 0, newCap)
			start = 0
		}
		bibNodeSlab = bibNodeSlab[:start+n]
		out := bibNodeSlab[start : start+n : start+n]
		copy(out, src)
		return out
	}

	for _, id := range e.bibOrder {
		it := e.itemsByID[id]
		if it == nil {
			continue
		}
		itemSC := e.sc
		activeLayout := bibStyle.Layout
		itemHasPrefix := hasPrefix
		itemHasSuffix := hasSuffix
		itemHasLayoutFmt := hasLayoutFmt
		if e.sc.hasLocalizedLayouts {
			var activeLang string
			activeLayout, activeLang = selectLayoutByLanguage(bibStyle.Layout, bibStyle.Layouts, it, e.sc.lang)
			itemSC = e.styleContextForLang(activeLang)
			itemHasPrefix = activeLayout.Affixes.Prefix != ""
			itemHasSuffix = activeLayout.Affixes.Suffix != ""
			itemHasLayoutFmt = !activeLayout.Formatting.IsEmpty()
		}
		initRenderContext(&bibRC, itemSC, it, modeBibliography)
		bibRC.groupSlab = &bibGroupSlab
		bibRC.citeNum = e.citeNums[id]
		bibRC.citeLabel = e.citeLabels[id]
		// Apply citation-computed yearSuffix, <if disambiguate="true"> level, and
		// disambiguate-add-names expansion to bibliography per CSL 1.0.2 §Disambiguation.
		bibRC.disamb = disambParams{
			extraNames:        e.itemDisamb[id].extraNames,
			yearSuffix:        e.itemDisamb[id].yearSuffix,
			disambiguateLevel: e.itemDisamb[id].disambiguateLevel,
		}

		bibScratch = bibScratch[:0]
		if itemHasPrefix {
			bibScratch = append(bibScratch, Node{Kind: NodeText, Text: activeLayout.Affixes.Prefix, fromAffix: true, Meta: MetaPrefix})
		}
		bodyStart := len(bibScratch)
		bibScratch = bibRC.appendLayoutElements(bibScratch, activeLayout)
		if bibRC.evalErr != nil && e.err == nil {
			e.err = bibRC.evalErr
		}
		if nodesEmpty(bibScratch[bodyStart:]) {
			continue
		}

		// Apply subsequent-author-substitute only if configured.
		if hasSubAuthor {
			var curNames []csl.Name
			var curTrunc bool
			if len(bibRC.renderedNames) > 0 {
				rg := bibRC.renderedNames[0]
				shown := rg.shown
				if shown > len(rg.names) {
					shown = len(rg.names)
				}
				curNames = rg.names[:shown]
				curTrunc = rg.truncated
			}
			body := bibScratch[bodyStart:]
			curNamesPlain := extractMetaPlain(body, MetaNames)
			sub := *bibStyle.SubsequentAuthorSubstitute
			rule := bibStyle.SubsequentAuthorSubstituteRule
			var replaced []Node
			if len(prevNames) > 0 && len(curNames) > 0 {
				replaced = applySubsequentAuthorSubstitute(body, prevNames, prevTrunc, curNames, curTrunc, sub, rule)
			} else if len(prevNames) == 0 && len(curNames) == 0 && prevNamesPlain != "" && curNamesPlain != "" && prevNamesPlain == curNamesPlain {
				replaced = replaceFirstMetaNames(body, sub)
			} else {
				replaced = body
			}
			if itemHasPrefix {
				bibScratch = append(bibScratch[:bodyStart], replaced...)
			} else {
				bibScratch = replaced
			}
			prevNames = curNames
			prevTrunc = curTrunc
			prevNamesPlain = curNamesPlain
		}

		if itemHasSuffix {
			sfx := Node{Kind: NodeText, Text: activeLayout.Affixes.Suffix, fromAffix: true, Meta: MetaSuffix}
			// Per CSL 1.0.2 (Display): attach layout/@suffix inside a trailing display block
			// rather than dangling outside its closing </div>.
			li := len(bibScratch) - 1
			for li >= 0 && nodesEmpty([]Node{bibScratch[li]}) {
				li--
			}
			if li >= 0 && bibScratch[li].Kind == NodeGroup && bibScratch[li].Display != "" {
				last := bibScratch[li]
				ch := make([]Node, len(last.Children)+1)
				copy(ch, last.Children)
				ch[len(last.Children)] = sfx
				last.Children = ch
				bibScratch[li] = last
			} else {
				bibScratch = append(bibScratch, sfx)
			}
		}

		entryNodes := allocBibNodes(bibScratch)
		var finalNodes []Node
		if itemHasLayoutFmt {
			finalNodes = bibRC.allocNodes(1)
			finalNodes[0] = Node{Kind: NodeGroup, Children: entryNodes, Formatting: activeLayout.Formatting}
		} else {
			finalNodes = entryNodes
		}

		bib.Entries = append(bib.Entries, BibliographyEntry{
			ID: id,
			Rendered: Rendered{
				Nodes:            finalNodes,
				punctInQ:         itemSC.punctInQuote,
				secondFieldAlign: bibStyle.SecondFieldAlign != "",
				OpenQuote:        itemSC.openQuote,
				CloseQuote:       itemSC.closeQuote,
				OpenInnerQ:       itemSC.openInnerQ,
				CloseInnerQ:      itemSC.closeInnerQ,
				localeQuotes:     e.localeQuotes,
			},
		})
	}
	return bib
}

func applySubsequentAuthorSubstitute(nodes []Node, prevNames []csl.Name, prevTrunc bool, curNames []csl.Name, curTrunc bool, sub string, rule csl.SubsequentAuthorSubstituteRule) []Node {
	// Check how many leading rendered names match identically.
	matchCount := 0
	for matchCount < len(prevNames) && matchCount < len(curNames) &&
		nameIdentityKey(prevNames[matchCount]) == nameIdentityKey(curNames[matchCount]) {
		matchCount++
	}
	if matchCount == 0 {
		return nodes
	}
	allMatch := matchCount == len(prevNames) && len(prevNames) == len(curNames) && prevTrunc == curTrunc

	switch rule {
	case "", csl.SubAuthorCompleteAll:
		if !allMatch {
			return nodes
		}
		return replaceFirstMetaNames(nodes, sub)
	case csl.SubAuthorCompleteEach:
		if !allMatch {
			return nodes
		}
		// Replace each name in the first MetaNames node with sub, preserving delimiters.
		parts := make([]string, len(curNames))
		for i := range parts {
			parts[i] = sub
		}
		return replaceFirstMetaNames(nodes, strings.Join(parts, ", "))
	case csl.SubAuthorPartialEach, csl.SubAuthorPartialFirst:
		if allMatch && rule == csl.SubAuthorPartialEach {
			parts := make([]string, len(curNames))
			for i := range parts {
				parts[i] = sub
			}
			return replaceFirstMetaNames(nodes, strings.Join(parts, ", "))
		}
		if rule == csl.SubAuthorPartialFirst && matchCount >= 1 && len(curNames) == 1 {
			return replaceFirstMetaNames(nodes, sub)
		}
	}
	return nodes
}

func hasAlnum(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func replaceFirstMetaNames(nodes []Node, replacement string) []Node {
	out := make([]Node, len(nodes))
	copy(out, nodes)
	replaced := false
	var walk func(ns []Node) []Node
	walk = func(ns []Node) []Node {
		res := make([]Node, 0, len(ns))
		for _, n := range ns {
			if !replaced && n.Meta == MetaNames {
				replaced = true
				if replacement != "" {
					res = append(res, Node{Kind: NodeText, Text: replacement, Meta: MetaNames})
				}
				continue
			}
			if !replaced && n.Kind == NodeGroup {
				n.Children = walk(n.Children)
			}
			res = append(res, n)
		}
		return res
	}
	return walk(out)
}

func extractFirstMetaNamesNodes(nodes []Node) []Node {
	for _, n := range nodes {
		if n.Meta == MetaNames {
			return []Node{n}
		}
		if n.Kind == NodeGroup {
			if found := extractFirstMetaNamesNodes(n.Children); len(found) > 0 {
				return found
			}
		}
	}
	return nil
}

func extractMetaPlain(nodes []Node, target ElemMeta) string {
	var first string
	hasFirst := false
	var sb strings.Builder
	var walk func(ns []Node)
	walk = func(ns []Node) {
		for i := range ns {
			n := &ns[i]
			if n.Meta == target {
				var piece string
				if n.Kind == NodeText {
					piece = n.Text
				} else {
					piece = Rendered{Nodes: ns[i : i+1]}.Plain()
				}
				if !hasFirst {
					first = piece
					hasFirst = true
				} else {
					if sb.Len() == 0 && first != "" {
						sb.WriteString(first)
					}
					sb.WriteString(piece)
				}
				continue
			}
			if n.Kind == NodeGroup {
				walk(n.Children)
			}
		}
	}
	walk(nodes)
	if sb.Len() > 0 {
		return strings.TrimSpace(sb.String())
	}
	return strings.TrimSpace(first)
}

// stripLeadingNamesNodes removes the first MetaNames node and any immediately following
// delimiter/affix separating it from the date/year.
func stripLeadingNamesNodes(nodes []Node) []Node {
	removed := false
	var walk func(ns []Node) []Node
	walk = func(ns []Node) []Node {
		var out []Node
		for _, n := range ns {
			if !removed && n.Meta == MetaNames {
				removed = true
				continue
			}
			if !removed && n.Kind == NodeGroup {
				child := n
				child.Children = walk(n.Children)
				if !nodesEmpty(child.Children) {
					out = append(out, child)
				}
				continue
			}
			out = append(out, n)
		}
		return out
	}
	res := walk(nodes)
	// Trim any leading delimiter/affix left exposed right after removing the leading names node.
	return trimLeadingDelims(res)
}

func trimLeadingDelims(nodes []Node) []Node {
	for len(nodes) > 0 {
		first := nodes[0]
		if first.Kind == NodeText && (first.Meta == MetaDelimiter || first.fromAffix || strings.TrimSpace(first.Text) == "" || first.Text == ", " || first.Text == ",") {
			nodes = nodes[1:]
			continue
		}
		if first.Kind == NodeGroup {
			trimmed := trimLeadingDelims(first.Children)
			if nodesEmpty(trimmed) {
				nodes = nodes[1:]
				continue
			}
			first.Children = trimmed
			nodes[0] = first
		}
		break
	}
	return nodes
}

func extractYearOnlyPlain(nodes []Node) string {
	var first string
	hasFirst := false
	var sb strings.Builder
	var walk func(ns []Node, inYear bool)
	walk = func(ns []Node, inYear bool) {
		for i := range ns {
			n := &ns[i]
			if n.Meta == MetaYearSuffix {
				continue
			}
			nowInYear := inYear || n.Meta == MetaYear
			if n.Kind == NodeText {
				if nowInYear && n.Text != "" {
					if !hasFirst {
						first = n.Text
						hasFirst = true
					} else {
						if sb.Len() == 0 {
							sb.WriteString(first)
						}
						sb.WriteString(n.Text)
					}
				}
			} else {
				walk(n.Children, nowInYear)
			}
		}
	}
	walk(nodes, false)
	if sb.Len() > 0 {
		return strings.TrimSpace(sb.String())
	}
	return strings.TrimSpace(first)
}

// generateCitationLabel builds an alphabetic citation label (e.g., "Asth00", "BrCh98", "DEFG26")
// per CSL 1.0.2 / citeproc conventions.
func generateCitationLabel(it *csl.Item) string {
	if s, ok := it.GetString(csl.VarCitationLabel); ok && s != "" {
		return s
	}
	var prefix string
	if authors, ok := it.GetNames(csl.VarAuthor); ok && len(authors) > 0 {
		switch len(authors) {
		case 1:
			pn := parseNameParts(authors[0])
			base := pn.family
			if base == "" {
				base = pn.literal
			}
			prefix = takeLetters(base, 4)
		case 2:
			var sb strings.Builder
			for i := 0; i < 2; i++ {
				pn := parseNameParts(authors[i])
				base := pn.family
				if base == "" {
					base = pn.literal
				}
				sb.WriteString(takeLetters(base, 2))
			}
			prefix = sb.String()
		default:
			maxN := len(authors)
			if maxN > 4 {
				maxN = 4
			}
			var sb strings.Builder
			for i := 0; i < maxN; i++ {
				pn := parseNameParts(authors[i])
				base := pn.family
				if base == "" {
					base = pn.literal
				}
				sb.WriteString(takeLetters(base, 1))
			}
			prefix = sb.String()
		}
	} else if title, ok := it.GetString(csl.VarTitle); ok {
		prefix = takeLetters(title, 4)
	}
	var yearPart string
	if dv, ok := it.GetDate(csl.VarIssued); ok && dv.Start != nil && dv.Start.HasYear {
		y := dv.Start.Year
		if y < 0 {
			y = -y
		}
		s := strconv.Itoa(y % 100)
		if len(s) == 1 {
			s = "0" + s
		}
		yearPart = s
	}
	return prefix + yearPart
}

func takeLetters(s string, n int) string {
	var sb strings.Builder
	count := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			sb.WriteRune(r)
			count++
			if count >= n {
				break
			}
		}
	}
	return sb.String()
}

// isCitationNumberSortKey reports whether key sorts exclusively by citation-number,
// either directly via variable="citation-number" or via a macro whose referenced
// variables are solely citation-number.
func isCitationNumberSortKey(style *csl.Style, key csl.SortKey) bool {
	if key.Variable == csl.VarCitationNumber {
		return true
	}
	if key.Macro == "" || style == nil {
		return false
	}
	visited := make(map[string]bool)
	hasCiteNum := false
	hasOther := false

	var walk func(elems []csl.Element)
	walk = func(elems []csl.Element) {
		for _, el := range elems {
			switch e := el.(type) {
			case *csl.Text:
				if e.Variable == csl.VarCitationNumber {
					hasCiteNum = true
				} else if e.Variable != "" {
					hasOther = true
				}
				if e.Macro != "" && !visited[e.Macro] {
					visited[e.Macro] = true
					if m := style.Macros[e.Macro]; m != nil {
						walk(m.Elements)
					}
				}
			case *csl.Number:
				if e.Variable == csl.VarCitationNumber {
					hasCiteNum = true
				} else if e.Variable != "" {
					hasOther = true
				}
			case *csl.Names:
				if len(e.Variables) > 0 {
					hasOther = true
				}
			case *csl.Date:
				if e.Variable != "" {
					hasOther = true
				}
			case *csl.Group:
				walk(e.Elements)
			case *csl.Choose:
				walk(e.If.Elements)
				for _, br := range e.ElseIf {
					walk(br.Elements)
				}
				walk(e.Else)
			}
		}
	}

	visited[key.Macro] = true
	if m := style.Macros[key.Macro]; m != nil {
		walk(m.Elements)
	}
	return hasCiteNum && !hasOther
}
