package citeproc

import (
	"fmt"
	"strconv"
	"strings"
)

// Session manages a stateful, ordered sequence of citation clusters for a document.
// Every mutation (InsertCluster, AppendCluster, UpdateCluster, RemoveCluster,
// MoveCluster, ApplyCitationsStep) performs a full document-wide recompute and
// returns a SessionUpdate listing the complete cluster outputs alongside the exact
// cluster IDs whose rendered output (ChangedIDs) or internal resolved state
// (TaintedIDs) changed since the previous state.
//
// Concurrency: like Processor, a Session is stateful and NOT safe for concurrent
// use from multiple goroutines without external synchronization.
type Session struct {
	proc         *Processor
	clusters     []Cluster
	nextAutoID   int
	prevHTML     map[string]string
	prevStateSig map[string]string
}

// SessionCluster holds the rendered output and change flags for one cluster
// in a SessionUpdate snapshot.
type SessionCluster struct {
	Index    int
	ID       string
	Rendered Rendered
	Items    []CiteItemOutput
	// Changed is true when this cluster was inserted/edited or its rendered HTML changed.
	Changed bool
	// Tainted is true when Changed is true OR an item's internal resolved state
	// (citation number, disambiguation level/peer group, or first-reference note number)
	// changed since the previous snapshot.
	Tainted bool
}

// SessionUpdate is returned by every Session mutation and contains the updated
// rendered clusters in document order together with the IDs of changed clusters.
type SessionUpdate struct {
	Clusters   []SessionCluster
	ChangedIDs []string
	TaintedIDs []string
}

// NewSession creates a new stateful document citation Session for style.
func NewSession(style *Style, opts ...Option) *Session {
	proc := NewProcessor(style, opts...)
	proc.citationModeExplicit = true
	return &Session{
		proc: proc,
	}
}

// AddItems registers or updates bibliographic items in the Session catalog.
func (s *Session) AddItems(items ...Item) {
	s.proc.AddItems(items...)
}

// RemoveItems removes bibliographic items from the Session catalog by ID.
func (s *Session) RemoveItems(ids ...string) {
	s.proc.RemoveItems(ids...)
}

// AddUncitedItems registers one or more item IDs to include in the Session
// bibliography even when they are not cited in any cluster.
func (s *Session) AddUncitedItems(ids ...string) {
	s.proc.AddUncitedItems(ids...)
}

// SetUncitedItems replaces the list of uncited item IDs included in the
// Session bibliography.
func (s *Session) SetUncitedItems(ids ...string) {
	s.proc.SetUncitedItems(ids...)
}

// EffectiveLocale returns the resolved BCP 47 locale tag used by this Session.
func (s *Session) EffectiveLocale() string {
	return s.proc.EffectiveLocale()
}

// Clusters returns a defensive copy of the current ordered citation clusters.
func (s *Session) Clusters() []Cluster {
	out := make([]Cluster, len(s.clusters))
	for i, cl := range s.clusters {
		cp := cl
		if len(cl.Items) > 0 {
			cp.Items = append([]CiteItem(nil), cl.Items...)
		}
		out[i] = cp
	}
	return out
}

// InsertCluster inserts cluster at 0-based position index (0 <= index <= len(Clusters)),
// recomputes the entire document, and returns the resulting SessionUpdate.
// If cluster.ID is empty, a unique ID is generated automatically.
func (s *Session) InsertCluster(index int, cluster Cluster) (SessionUpdate, error) {
	if index < 0 || index > len(s.clusters) {
		return SessionUpdate{}, fmt.Errorf("citeproc: insert index %d out of range [0,%d]", index, len(s.clusters))
	}
	cluster = s.ensureClusterID(cluster)
	if s.indexOf(cluster.ID) >= 0 {
		return SessionUpdate{}, fmt.Errorf("citeproc: duplicate cluster ID %q", cluster.ID)
	}
	if err := s.proc.validateClusterItems(cluster); err != nil {
		return SessionUpdate{}, err
	}
	s.clusters = append(s.clusters, Cluster{})
	copy(s.clusters[index+1:], s.clusters[index:])
	s.clusters[index] = cloneCluster(cluster)
	return s.recompute(cluster.ID)
}

// AppendCluster appends cluster to the end of the document and recomputes.
func (s *Session) AppendCluster(cluster Cluster) (SessionUpdate, error) {
	return s.InsertCluster(len(s.clusters), cluster)
}

// UpdateCluster replaces the existing cluster with matching cluster.ID in place
// and recomputes the entire document.
func (s *Session) UpdateCluster(cluster Cluster) (SessionUpdate, error) {
	if cluster.ID == "" {
		return SessionUpdate{}, fmt.Errorf("citeproc: update cluster requires non-empty ID")
	}
	idx := s.indexOf(cluster.ID)
	if idx < 0 {
		return SessionUpdate{}, fmt.Errorf("citeproc: cluster %q not found", cluster.ID)
	}
	if err := s.proc.validateClusterItems(cluster); err != nil {
		return SessionUpdate{}, err
	}
	s.clusters[idx] = cloneCluster(cluster)
	return s.recompute(cluster.ID)
}

// RemoveCluster deletes the cluster with the given ID and recomputes the entire document.
func (s *Session) RemoveCluster(id string) (SessionUpdate, error) {
	idx := s.indexOf(id)
	if idx < 0 {
		return SessionUpdate{}, fmt.Errorf("citeproc: cluster %q not found", id)
	}
	s.clusters = append(s.clusters[:idx], s.clusters[idx+1:]...)
	return s.recompute("")
}

// MoveCluster moves the cluster with the given ID to 0-based position toIndex
// (0 <= toIndex < len(Clusters)) and recomputes the entire document.
func (s *Session) MoveCluster(id string, toIndex int) (SessionUpdate, error) {
	from := s.indexOf(id)
	if from < 0 {
		return SessionUpdate{}, fmt.Errorf("citeproc: cluster %q not found", id)
	}
	if toIndex < 0 || toIndex >= len(s.clusters) {
		return SessionUpdate{}, fmt.Errorf("citeproc: move target index %d out of range [0,%d)", toIndex, len(s.clusters))
	}
	cl := s.clusters[from]
	s.clusters = append(s.clusters[:from], s.clusters[from+1:]...)
	s.clusters = append(s.clusters, Cluster{})
	copy(s.clusters[toIndex+1:], s.clusters[toIndex:])
	s.clusters[toIndex] = cl
	return s.recompute(id)
}

// ClusterPlacement specifies one cluster's position and note metadata in ApplyCitationsStep.
type ClusterPlacement struct {
	ID        string
	NoteIndex int
	HasNote   bool
}

// ApplyCitationsStep inserts or updates cluster and reorders/updates note indices
// according to placements, then recomputes the entire document and reports all
// changed and tainted clusters.
func (s *Session) ApplyCitationsStep(cluster Cluster, placements []ClusterPlacement) (SessionUpdate, error) {
	cluster = s.ensureClusterID(cluster)
	byID := make(map[string]Cluster, len(s.clusters)+1)
	for _, cl := range s.clusters {
		byID[cl.ID] = cl
	}
	byID[cluster.ID] = cloneCluster(cluster)

	next := make([]Cluster, 0, len(placements))
	for _, pl := range placements {
		cl, ok := byID[pl.ID]
		if !ok {
			continue
		}
		if pl.HasNote {
			cl.NoteIndex = pl.NoteIndex
		}
		next = append(next, cl)
	}
	s.clusters = next
	return s.recompute(cluster.ID)
}

// Bibliography returns the sorted, disambiguated bibliography for the current Session state.
func (s *Session) Bibliography() (Bibliography, error) {
	return s.proc.Bibliography()
}

func (s *Session) ensureClusterID(cl Cluster) Cluster {
	if cl.ID == "" {
		for {
			s.nextAutoID++
			candidate := fmt.Sprintf("CLUSTER-%d", s.nextAutoID)
			if s.indexOf(candidate) < 0 {
				cl.ID = candidate
				break
			}
		}
	}
	return cl
}

func (s *Session) indexOf(id string) int {
	for i := range s.clusters {
		if s.clusters[i].ID == id {
			return i
		}
	}
	return -1
}

func cloneCluster(cl Cluster) Cluster {
	cp := cl
	if len(cl.Items) > 0 {
		cp.Items = append([]CiteItem(nil), cl.Items...)
	}
	return cp
}

func (s *Session) recompute(activeID string) (SessionUpdate, error) {
	s.proc.ResetClusters()
	if s.proc.initErr != nil {
		return SessionUpdate{}, s.proc.initErr
	}
	if s.proc.style == nil {
		return SessionUpdate{}, fmt.Errorf("citeproc: nil style")
	}
	if s.proc.style.Citation == nil || s.proc.style.Citation.Layout == nil {
		return SessionUpdate{}, fmt.Errorf("citeproc: style has no <citation><layout>")
	}
	s.proc.clusters = make([]Cluster, len(s.clusters))
	for i, cl := range s.clusters {
		s.proc.clusters[i] = cloneCluster(cl)
	}
	s.proc.citationModeExplicit = true
	s.proc.dirty = true

	outputs, err := s.proc.CitationClusters()
	if err != nil {
		return SessionUpdate{}, err
	}

	eng := s.proc.engine
	curHTML := make(map[string]string, len(s.clusters))
	curSig := make(map[string]string, len(s.clusters))
	update := SessionUpdate{
		Clusters: make([]SessionCluster, len(s.clusters)),
	}

	for i, cl := range s.clusters {
		out := outputs[i]
		html := out.Rendered.HTML()
		sig := clusterStateSignature(eng, i)
		curHTML[cl.ID] = html
		curSig[cl.ID] = sig

		changed := cl.ID == activeID
		if !changed && s.prevHTML != nil {
			prev, existed := s.prevHTML[cl.ID]
			if !existed || prev != html {
				changed = true
			}
		} else if s.prevHTML == nil {
			changed = true
		}

		tainted := changed
		if !tainted && s.prevStateSig != nil {
			if prevSig, existed := s.prevStateSig[cl.ID]; !existed || prevSig != sig {
				tainted = true
			}
		}

		update.Clusters[i] = SessionCluster{
			Index:    i,
			ID:       cl.ID,
			Rendered: out.Rendered,
			Items:    out.Items,
			Changed:  changed,
			Tainted:  tainted,
		}
		if changed {
			update.ChangedIDs = append(update.ChangedIDs, cl.ID)
		}
		if tainted {
			update.TaintedIDs = append(update.TaintedIDs, cl.ID)
		}
	}

	s.prevHTML = curHTML
	s.prevStateSig = curSig
	return update, nil
}

// clusterStateSignature builds a compact deterministic string encoding the internal
// resolved state of cluster ci's items (citation numbers, disambiguation params,
// and first-reference note numbers when used by the style).
func clusterStateSignature(eng *engine, ci int) string {
	if eng == nil || ci < 0 || ci >= len(eng.resolved) {
		return ""
	}
	rc := eng.resolved[ci]
	var sb strings.Builder
	for i, rci := range rc.items {
		if i > 0 {
			sb.WriteByte('|')
		}
		id := rci.item.ID
		d := eng.itemDisamb[id]
		sb.WriteString(id)
		sb.WriteByte(':')
		if eng.sc.usesCitationNumber {
			sb.WriteString(strconv.Itoa(rci.citeNum))
		}
		sb.WriteByte(',')
		sb.WriteString(strconv.Itoa(d.yearSuffix))
		sb.WriteByte(',')
		sb.WriteString(strconv.Itoa(d.extraNames))
		sb.WriteByte(',')
		sb.WriteString(strconv.Itoa(d.disambiguateLevel))
		if eng.sc.usesFirstRefNoteNum {
			sb.WriteByte(',')
			sb.WriteString(strconv.Itoa(eng.firstSeenNote[id]))
		}
	}
	return sb.String()
}
