package widgets

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/thebanri/limoni/core/driver"
)

// ErrVirtualStale reports that a refresh result was superseded by a newer
// refresh before it could be committed to the viewport cache.
var ErrVirtualStale = errors.New("virtual data: stale refresh result")
var ErrVirtualBusy = errors.New("virtual data: refresh already in progress")

// rowTextCacheLimit bounds rowTextCache to a few screens of rows. When it is
// reached the cache is cleared, so scrolling a long list does not keep the
// text of every row it has ever drawn.
const rowTextCacheLimit = 256

// RowID is a stable identity independent of the row's current index.
type RowID string

// Row is a virtualized data row.
type Row struct {
	ID    RowID
	Cells []TableCell
	Text  string
	// Height is the number of terminal rows occupied by this item. Zero uses
	// the default one-cell row height.
	Height uint16
}

// VirtualDataSource supplies rows asynchronously.
type VirtualDataSource interface {
	RowCount(context.Context) (int, error)
	RowAt(context.Context, int) (Row, error)
	RowID(int) RowID
}

// VirtualQuery describes optional provider-side filtering and sorting. It
// keeps large datasets from being loaded into the client cache.
type VirtualQuery struct {
	Filter         string
	SortKey        string
	SortDescending bool
}

// VirtualQueryable is an optional extension to VirtualDataSource. Providers
// can implement it to execute filtering/sorting remotely or incrementally.
type VirtualQueryable interface {
	VirtualDataSource
	ApplyQuery(context.Context, VirtualQuery) error
}

type VirtualQueuePolicy uint8

const (
	VirtualLatestOnly VirtualQueuePolicy = iota
	VirtualDropOldest
	VirtualDropLatest
	VirtualSequential
)

type VirtualQueueStats struct {
	Active, QueueLength                          int
	Started, Completed, Canceled, Stale, Dropped uint64
}

type VirtualStatus uint8

const (
	VirtualIdle VirtualStatus = iota
	VirtualLoading
	VirtualReady
	VirtualError
	VirtualEmpty
)

// VirtualDataState is a concurrency-safe viewport cache.
type VirtualDataState struct {
	// What a VirtualDataView drew last, for its mouse handler, which is
	// built once. Touched only by the drawing goroutine, not under mu.
	viewOnMouse  func(driver.MouseEvent)
	viewOffset   *int
	viewFirst    int
	viewVisible  int
	viewTop      uint16
	viewHeight   int
	viewOnSelect func(int, Row)

	mu                sync.RWMutex
	rows              map[int]Row
	selected          RowID
	lastSelectedIndex int
	selectedSet       map[RowID]struct{}
	queryResult       VirtualQueryResult
	status            VirtualStatus
	err               error
	count             int
	filter            string
	sortKey           string
	sortDesc          bool
	// cachedFilter/cachedSortKey/cachedSortDesc record the query that produced
	// the rows currently in s.rows. Refresh compares the live query against
	// these to decide whether the cache still answers the request; without the
	// distinction a SetFilter followed by Refresh serves unfiltered rows.
	cachedFilter   string
	cachedSortKey  string
	cachedSortDesc bool
	generation     uint64
	cancel         context.CancelFunc
	queuePolicy    VirtualQueuePolicy
	activeDone     chan struct{}
	stats          VirtualQueueStats
	rowTextCache   map[RowID]string
	lastOffset     int
	lastSticky     int
}

func NewVirtualDataState() *VirtualDataState {
	return &VirtualDataState{
		rows:         make(map[int]Row),
		status:       VirtualIdle,
		queuePolicy:  VirtualLatestOnly,
		selectedSet:  make(map[RowID]struct{}),
		rowTextCache: make(map[RowID]string),
	}
}

func (s *VirtualDataState) SetQueuePolicy(policy VirtualQueuePolicy) {
	s.mu.Lock()
	s.queuePolicy = policy
	s.mu.Unlock()
}
func (s *VirtualDataState) QueuePolicy() VirtualQueuePolicy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.queuePolicy
}

func (s *VirtualDataState) QueueStats() VirtualQueueStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stats := s.stats
	if s.activeDone != nil {
		stats.Active = 1
	}
	return stats
}
func (s *VirtualDataState) SelectedIndex() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for index, row := range s.rows {
		if row.ID == s.selected {
			return index
		}
	}
	return -1
}
func (s *VirtualDataState) RemapSelection() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.selected == "" {
		return false
	}
	for idx, row := range s.rows {
		if row.ID == s.selected {
			s.lastSelectedIndex = idx
			return true
		}
	}
	// Selection went out of viewport. Remap to closest loaded index.
	if len(s.rows) == 0 {
		s.selected = ""
		return false
	}
	closestIdx := -1
	minDiff := -1
	for idx := range s.rows {
		diff := idx - s.lastSelectedIndex
		if diff < 0 {
			diff = -diff
		}
		if minDiff == -1 || diff < minDiff {
			minDiff = diff
			closestIdx = idx
		}
	}
	if closestIdx != -1 {
		s.selected = s.rows[closestIdx].ID
		s.lastSelectedIndex = closestIdx
		return true
	}
	s.selected = ""
	return false
}

func (s *VirtualDataState) ToggleSelect(id RowID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.selectedSet == nil {
		s.selectedSet = make(map[RowID]struct{})
	}
	if _, ok := s.selectedSet[id]; ok {
		delete(s.selectedSet, id)
	} else {
		s.selectedSet[id] = struct{}{}
	}
}

func (s *VirtualDataState) IsSelected(id RowID) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.selectedSet == nil {
		return false
	}
	_, ok := s.selectedSet[id]
	return ok
}

func (s *VirtualDataState) ClearSelected() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.selectedSet = make(map[RowID]struct{})
	s.selected = ""
}

func (s *VirtualDataState) SelectedSet() map[RowID]struct{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make(map[RowID]struct{}, len(s.selectedSet))
	for k := range s.selectedSet {
		res[k] = struct{}{}
	}
	return res
}

type VirtualQueryResult struct {
	Count    int
	Filtered int
	Offset   int
}

func (s *VirtualDataState) QueryResult() VirtualQueryResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.queryResult
}

func (s *VirtualDataState) Status() (VirtualStatus, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status, s.err
}
func (s *VirtualDataState) Count() int { s.mu.RLock(); defer s.mu.RUnlock(); return s.count }
func (s *VirtualDataState) Row(index int) (Row, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row, ok := s.rows[index]
	return row, ok
}
func (s *VirtualDataState) Selected() RowID { s.mu.RLock(); defer s.mu.RUnlock(); return s.selected }
func (s *VirtualDataState) Select(id RowID) {
	s.mu.Lock()
	s.selected = id
	for idx, r := range s.rows {
		if r.ID == id {
			s.lastSelectedIndex = idx
			break
		}
	}
	s.mu.Unlock()
}

// FilterQuery returns the current incremental viewport filter.
func (s *VirtualDataState) FilterQuery() string { s.mu.RLock(); defer s.mu.RUnlock(); return s.filter }

// SetFilter updates the filter without discarding stable selection identity.
// Refresh should be called afterwards to load the filtered provider viewport.
func (s *VirtualDataState) SetFilter(query string) { s.mu.Lock(); s.filter = query; s.mu.Unlock() }

func (s *VirtualDataState) SetSort(key string, descending bool) {
	s.mu.Lock()
	s.sortKey, s.sortDesc = key, descending
	s.mu.Unlock()
}

// FilterCached applies an incremental fuzzy-like case-insensitive filter to
// already loaded rows and recycles the cache map without changing RowIDs.
func (s *VirtualDataState) FilterCached(query string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.filter = query
	if query == "" {
		return
	}
	filtered := make(map[int]Row, len(s.rows))
	for index, row := range s.rows {
		if strings.Contains(strings.ToLower(row.Text), strings.ToLower(query)) {
			filtered[index] = row
		}
	}
	s.rows = filtered
}

// SortCached sorts loaded rows deterministically by text while preserving the
// selected RowID. It is intentionally cache-local for virtual data sources.
func (s *VirtualDataState) SortCached(less func(a, b Row) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	indices := make([]int, 0, len(s.rows))
	rows := make([]Row, 0, len(s.rows))
	for index, row := range s.rows {
		indices = append(indices, index)
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool { return less(rows[i], rows[j]) })
	s.rows = make(map[int]Row, len(rows))
	for i, row := range rows {
		s.rows[indices[i]] = row
	}
}

// Typeahead returns the first loaded row whose text starts with query.
func (s *VirtualDataState) Typeahead(query string) (RowID, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	query = strings.ToLower(query)
	indices := make([]int, 0, len(s.rows))
	for index := range s.rows {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	for _, index := range indices {
		row := s.rows[index]
		if strings.HasPrefix(strings.ToLower(row.Text), query) {
			return row.ID, true
		}
	}
	return "", false
}

// Refresh loads the count and a viewport plus prefetch rows synchronously for
// deterministic callers; the provider itself may perform async I/O.
func (s *VirtualDataState) Refresh(ctx context.Context, source VirtualDataSource, first, visible, prefetch int) error {
	if ctx == nil {
		ctx = context.Background()
	}

	last := first + visible + prefetch
	if first < 0 {
		first = 0
	}

	// 1. Viewport Caching Check: If requested range is already fully loaded, return immediately.
	s.mu.RLock()
	if (s.status == VirtualReady || s.status == VirtualEmpty) && s.filter == s.cachedFilter && s.sortKey == s.cachedSortKey && s.sortDesc == s.cachedSortDesc {
		clipLast := last
		if s.count > 0 && clipLast > s.count {
			clipLast = s.count
		}
		hasAll := true
		for i := first; i < clipLast; i++ {
			if _, ok := s.rows[i]; !ok {
				hasAll = false
				break
			}
		}
		if hasAll {
			s.mu.RUnlock()
			return nil
		}
	}
	s.mu.RUnlock()

	s.mu.Lock()
	for s.activeDone != nil {
		policy := s.queuePolicy
		if policy == VirtualDropLatest {
			s.stats.Dropped++
			s.mu.Unlock()
			return ErrVirtualBusy
		}
		if policy == VirtualSequential {
			s.stats.QueueLength++
			done := s.activeDone
			s.mu.Unlock()
			<-done
			s.mu.Lock()
			s.stats.QueueLength--
			continue
		}
		if s.cancel != nil {
			s.cancel()
			s.stats.Canceled++
			s.stats.Dropped++
		}
		break
	}
	if s.cancel != nil {
		s.cancel()
		s.stats.Canceled++
	}
	requestCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.generation++
	generation := s.generation
	s.stats.Started++
	s.activeDone = make(chan struct{})
	activeDone := s.activeDone
	s.status = VirtualLoading
	s.err = nil
	query := VirtualQuery{Filter: s.filter, SortKey: s.sortKey, SortDescending: s.sortDesc}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.generation == generation {
			s.cancel = nil
			if s.activeDone == activeDone {
				close(activeDone)
				s.activeDone = nil
			}
		}
		s.mu.Unlock()
	}()
	if err := requestCtx.Err(); err != nil {
		s.mu.Lock()
		if s.generation == generation {
			s.status, s.err = VirtualError, err
			s.stats.Canceled++
		}
		s.mu.Unlock()
		return err
	}
	if queryable, ok := source.(VirtualQueryable); ok && (query.Filter != "" || query.SortKey != "") {
		if err := queryable.ApplyQuery(requestCtx, query); err != nil {
			s.mu.Lock()
			if s.generation != generation {
				s.stats.Stale++
				s.mu.Unlock()
				return ErrVirtualStale
			}
			s.status, s.err = VirtualError, err
			s.mu.Unlock()
			return err
		}
	}
	count, err := source.RowCount(requestCtx)
	if err != nil {
		s.mu.Lock()
		if s.generation != generation {
			s.stats.Stale++
			s.mu.Unlock()
			return ErrVirtualStale
		}
		s.status = VirtualError
		s.err = err
		s.stats.Canceled++
		s.mu.Unlock()
		return err
	}
	if count < 0 {
		count = 0
	}
	if last > count {
		last = count
	}

	// 2. Incremental Loading Check: Fetch only rows missing from s.rows.
	s.mu.Lock()
	if s.generation != generation {
		s.stats.Stale++
		s.mu.Unlock()
		return ErrVirtualStale
	}
	if s.rows == nil {
		s.rows = make(map[int]Row)
	}

	// Rows cached under a different filter or sort answer a different question:
	// the provider re-indexes its result set per query, so index i is not the
	// same row before and after. Drop them, or the loop below skips them as
	// already loaded and the viewport keeps serving the previous query.
	if s.cachedFilter != query.Filter || s.cachedSortKey != query.SortKey || s.cachedSortDesc != query.SortDescending {
		clear(s.rows)
		s.cachedFilter, s.cachedSortKey, s.cachedSortDesc = query.Filter, query.SortKey, query.SortDescending
	}

	for i := first; i < last; i++ {
		if _, ok := s.rows[i]; ok {
			continue
		}
		s.mu.Unlock()
		row, rowErr := source.RowAt(requestCtx, i)
		s.mu.Lock()
		if s.generation != generation {
			s.stats.Stale++
			s.mu.Unlock()
			return ErrVirtualStale
		}
		if rowErr != nil {
			s.status = VirtualError
			s.err = rowErr
			s.stats.Canceled++
			s.mu.Unlock()
			return rowErr
		}
		s.rows[i] = row
	}

	// 3. Cache Eviction: Retain only viewport and prefetch rows in s.rows map
	for idx := range s.rows {
		if idx < first || idx >= last {
			delete(s.rows, idx)
		}
	}

	s.count = count
	s.status = VirtualReady
	if count == 0 {
		s.status = VirtualEmpty
	}
	s.queryResult = VirtualQueryResult{
		Count:    count,
		Filtered: len(s.rows),
		Offset:   first,
	}
	s.stats.Completed++
	s.mu.Unlock()
	return nil
}

func (s *VirtualDataState) CachedRowText(row Row, offset, sticky int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rowTextCache == nil {
		s.rowTextCache = make(map[RowID]string)
	}
	if s.lastOffset != offset || s.lastSticky != sticky {
		s.rowTextCache = make(map[RowID]string)
		s.lastOffset = offset
		s.lastSticky = sticky
	}
	if text, ok := s.rowTextCache[row.ID]; ok {
		return text
	}
	text := virtualRowText(row, offset, sticky)
	if len(s.rowTextCache) >= rowTextCacheLimit {
		clear(s.rowTextCache)
	}
	s.rowTextCache[row.ID] = text
	return text
}

// RefreshLatest starts a refresh asynchronously. Starting another refresh on
// the same state cancels this one and makes its result stale.
func (s *VirtualDataState) RefreshLatest(ctx context.Context, source VirtualDataSource, first, visible, prefetch int) <-chan error {
	done := make(chan error, 1)
	go func() {
		done <- s.Refresh(ctx, source, first, visible, prefetch)
		close(done)
	}()
	return done
}

// viewMouseHandler scrolls a VirtualDataView with the wheel and selects the
// row under a left click, from the last frame's layout.
func (s *VirtualDataState) viewMouseHandler() func(driver.MouseEvent) {
	if s.viewOnMouse == nil {
		s.viewOnMouse = func(ev driver.MouseEvent) {
			switch ev.Button {
			case driver.MouseScrollUp:
				if s.viewOffset != nil && *s.viewOffset > 0 {
					(*s.viewOffset)--
				}
			case driver.MouseScrollDown:
				if s.viewOffset != nil {
					if max := s.Count() - s.viewHeight; *s.viewOffset < max {
						(*s.viewOffset)++
					}
				}
			case driver.MouseLeft:
				relY := int(ev.Y) - int(s.viewTop)
				if relY < 0 || relY >= s.viewVisible {
					return
				}
				index := s.viewFirst + relY
				if item, ok := s.Row(index); ok {
					s.Select(item.ID)
					if s.viewOnSelect != nil {
						s.viewOnSelect(index, item)
					}
				}
			}
		}
	}
	return s.viewOnMouse
}
