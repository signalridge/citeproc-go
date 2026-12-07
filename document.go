package citeproc

import (
	"fmt"
)

// ClusterDelta describes one citation cluster that was added or changed
// (either in rendered output or internal resolved state) during a document update.
type ClusterDelta struct {
	ID       string
	Index    int
	Rendered Rendered
	Items    []CiteItemOutput
	// TextChanged is true when this cluster is new or its rendered HTML changed
	// compared to the previous committed document snapshot.
	TextChanged bool
	// StateChanged is true when TextChanged is true OR the cluster's internal
	// resolved state (citation numbers, year suffixes, disambiguation level,
	// or first-reference note number) changed since the previous snapshot.
	StateChanged bool
}

// DocumentUpdate summarizes the minimal set of cluster and bibliography changes
// resulting from SetClusters, UpsertCluster, or DeleteCluster.
type DocumentUpdate struct {
	ChangedClusters   []ClusterDelta
	RemovedClusterIDs []string
	BibChanged        bool
	Bibliography      *Bibliography
}

// SetClusters replaces all document citation clusters in document order, performs
// a full CSL 1.0.2 resolution pass (sorting, disambiguation, numbering, collapsing,
// positions), and returns the minimal diff against the previous committed snapshot.
//
// Calling SetClusters enters explicit citation mode: passing an empty slice clears
// all citations and causes Bibliography() to return an empty Bibliography rather
// than falling back to all catalog items.
func (p *Processor) SetClusters(clusters []Cluster) (DocumentUpdate, error) {
	if p.initErr != nil {
		return DocumentUpdate{}, p.initErr
	}
	if p.style == nil {
		return DocumentUpdate{}, fmt.Errorf("citeproc: nil style")
	}
	if p.style.Citation == nil || p.style.Citation.Layout == nil {
		return DocumentUpdate{}, fmt.Errorf("citeproc: style has no <citation><layout>")
	}

	// Pre-populate explicit IDs first so auto-allocated IDs never collide with them.
	seen := make(map[string]bool, len(clusters))
	for _, cl := range clusters {
		if cl.ID == "" {
			continue
		}
		if seen[cl.ID] {
			return DocumentUpdate{}, fmt.Errorf("citeproc: duplicate cluster ID %q", cl.ID)
		}
		seen[cl.ID] = true
	}
	next := make([]Cluster, len(clusters))
	for i, cl := range clusters {
		if err := p.validateClusterItems(cl); err != nil {
			return DocumentUpdate{}, err
		}
		cp := cloneCluster(cl)
		if cp.ID == "" {
			cp.ID = p.allocateClusterID(seen)
			seen[cp.ID] = true
		}
		next[i] = cp
	}

	p.clusters = next
	p.citationModeExplicit = true
	p.dirty = true
	p.ensureResolved()
	if p.engine.err != nil {
		return DocumentUpdate{}, p.engine.err
	}

	eng := p.engine
	curHTML := make(map[string]string, len(next))
	curSig := make(map[string]string, len(next))
	curOrder := make([]string, len(next))
	var update DocumentUpdate

	for i, cl := range next {
		out := eng.buildClusterWithItems(i)
		html := out.Rendered.HTML()
		sig := clusterStateSignature(eng, i)
		curHTML[cl.ID] = html
		curSig[cl.ID] = sig
		curOrder[i] = cl.ID

		textChanged := true
		if p.prevClusterHTML != nil {
			if prev, existed := p.prevClusterHTML[cl.ID]; existed && prev == html {
				textChanged = false
			}
		}
		stateChanged := textChanged
		if !stateChanged && p.prevClusterSig != nil {
			if prevSig, existed := p.prevClusterSig[cl.ID]; !existed || prevSig != sig {
				stateChanged = true
			}
		}

		if textChanged || stateChanged {
			update.ChangedClusters = append(update.ChangedClusters, ClusterDelta{
				ID:           cl.ID,
				Index:        i,
				Rendered:     out.Rendered,
				Items:        out.Items,
				TextChanged:  textChanged,
				StateChanged: stateChanged,
			})
		}
	}

	for _, prevID := range p.prevClusterOrder {
		if _, exists := curHTML[prevID]; !exists {
			update.RemovedClusterIDs = append(update.RemovedClusterIDs, prevID)
		}
	}

	if p.style.Bibliography != nil && p.style.Bibliography.Layout != nil {
		bib := eng.buildBibliography()
		if eng.err != nil {
			return DocumentUpdate{}, eng.err
		}
		bibHTML := bib.HTML()
		update.Bibliography = &bib
		if !p.hasPrevBib || bibHTML != p.prevBibHTML {
			update.BibChanged = true
		}
		p.prevBibHTML = bibHTML
		p.hasPrevBib = true
	}

	p.prevClusterHTML = curHTML
	p.prevClusterSig = curSig
	p.prevClusterOrder = curOrder
	return update, nil
}

// UpsertCluster inserts a new cluster at index (or appends when index < 0),
// or updates an existing cluster with matching cluster.ID (moving it to index
// when index >= 0), and returns the resulting DocumentUpdate.
func (p *Processor) UpsertCluster(index int, cluster Cluster) (DocumentUpdate, error) {
	cp := cloneCluster(cluster)
	existing := -1
	if cp.ID != "" {
		for i := range p.clusters {
			if p.clusters[i].ID == cp.ID {
				existing = i
				break
			}
		}
	}

	next := make([]Cluster, 0, len(p.clusters)+1)
	if existing >= 0 {
		for i := range p.clusters {
			if i != existing {
				next = append(next, cloneCluster(p.clusters[i]))
			}
		}
		target := existing
		if index >= 0 {
			target = index
			if target > len(next) {
				return DocumentUpdate{}, fmt.Errorf("citeproc: upsert index %d out of range [0,%d]", index, len(next))
			}
		}
		next = append(next, Cluster{})
		copy(next[target+1:], next[target:])
		next[target] = cp
	} else {
		for i := range p.clusters {
			next = append(next, cloneCluster(p.clusters[i]))
		}
		target := len(next)
		if index >= 0 {
			if index > len(next) {
				return DocumentUpdate{}, fmt.Errorf("citeproc: upsert index %d out of range [0,%d]", index, len(next))
			}
			target = index
		}
		next = append(next, Cluster{})
		copy(next[target+1:], next[target:])
		next[target] = cp
	}
	return p.SetClusters(next)
}

// DeleteCluster removes the cluster with the given ID and returns the resulting DocumentUpdate.
func (p *Processor) DeleteCluster(id string) (DocumentUpdate, error) {
	idx := -1
	for i := range p.clusters {
		if p.clusters[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return DocumentUpdate{}, fmt.Errorf("citeproc: cluster %q not found", id)
	}
	next := make([]Cluster, 0, len(p.clusters)-1)
	for i := range p.clusters {
		if i != idx {
			next = append(next, cloneCluster(p.clusters[i]))
		}
	}
	return p.SetClusters(next)
}

// PreviewCluster renders cluster as if it were inserted at index (or replacing
// an existing cluster with matching ID when index < 0, or appended when index < 0
// and ID is new) without mutating Processor state.
func (p *Processor) PreviewCluster(index int, cluster Cluster) (ClusterOutput, error) {
	if p.initErr != nil {
		return ClusterOutput{}, p.initErr
	}
	if p.style == nil {
		return ClusterOutput{}, fmt.Errorf("citeproc: nil style")
	}
	if p.style.Citation == nil || p.style.Citation.Layout == nil {
		return ClusterOutput{}, fmt.Errorf("citeproc: style has no <citation><layout>")
	}
	if err := p.validateClusterItems(cluster); err != nil {
		return ClusterOutput{}, err
	}

	cp := cloneCluster(cluster)
	existing := -1
	if cp.ID != "" {
		for i := range p.clusters {
			if p.clusters[i].ID == cp.ID {
				existing = i
				break
			}
		}
	}

	temp := make([]Cluster, 0, len(p.clusters)+1)
	var target int
	if existing >= 0 {
		for i := range p.clusters {
			if i != existing {
				temp = append(temp, cloneCluster(p.clusters[i]))
			}
		}
		target = existing
		if index >= 0 {
			if index > len(temp) {
				return ClusterOutput{}, fmt.Errorf("citeproc: preview index %d out of range [0,%d]", index, len(temp))
			}
			target = index
		}
		temp = append(temp, Cluster{})
		copy(temp[target+1:], temp[target:])
		temp[target] = cp
	} else {
		for i := range p.clusters {
			temp = append(temp, cloneCluster(p.clusters[i]))
		}
		target = len(temp)
		if index >= 0 {
			if index > len(temp) {
				return ClusterOutput{}, fmt.Errorf("citeproc: preview index %d out of range [0,%d]", index, len(temp))
			}
			target = index
		}
		temp = append(temp, Cluster{})
		copy(temp[target+1:], temp[target:])
		temp[target] = cp
	}

	sc := newStyleContext(p.style, p.locales, p.overrideLang, p.collator)
	sc.cjkFullShortName = p.cjkFullShortName
	eng := newEngine(sc, p.itemsByID, p.itemOrder, p.uncitedOrder, temp, true)
	eng.run()
	if eng.err != nil {
		return ClusterOutput{}, eng.err
	}
	return eng.buildClusterWithItems(target), nil
}

func (p *Processor) allocateClusterID(used map[string]bool) string {
	for {
		p.nextAutoClusterID++
		candidate := fmt.Sprintf("CLUSTER-%d", p.nextAutoClusterID)
		if !used[candidate] {
			return candidate
		}
	}
}
