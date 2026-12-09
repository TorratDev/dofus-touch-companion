package economy

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
	"dofus-touch-companion/internal/vision"
)

// HDVExtractor abstracts vision extraction for the async staging queue.
type HDVExtractor interface {
	ExtractHDV(ctx context.Context, pngBytes []byte, cropBox store.HDVCropBox) (vision.HDVExtraction, error)
}

// HDVJob tracks one queued or processed HDV screenshot capture.
type HDVJob struct {
	ID               string `json:"id"`
	ScreenshotName   string `json:"screenshot_name"`
	ThumbnailDataURI string `json:"thumbnail_data_uri,omitempty"`
	Status           string `json:"status"` // queued | processing | done | error
	ViewType         string `json:"view_type,omitempty"`
	Error            string `json:"error,omitempty"`
	CreatedAt        string `json:"created_at"`
}

// StagedRow is a deduplicated, editable HDV price row awaiting user Confirm & Save.
type StagedRow struct {
	RowID             string           `json:"row_id"`
	RawName           string           `json:"raw_name"`
	SelectedItemID    int              `json:"selected_item_id"`
	SelectedItemName  string           `json:"selected_item_name"`
	Candidates        []MatchCandidate `json:"candidates,omitempty"`
	ViewType          string           `json:"view_type"`
	Price1            int64            `json:"price_1"`
	Price10           int64            `json:"price_10"`
	Price100          int64            `json:"price_100"`
	SecondLowestPrice int64            `json:"second_lowest_price,omitempty"`
	Checked           bool             `json:"checked"`
	Anomalies         []Anomaly        `json:"anomalies,omitempty"`
	Sources           []string         `json:"sources"`
	ThumbnailDataURI  string           `json:"thumbnail_data_uri,omitempty"`
}

// HDVQueueSnapshot is the thread-safe UI state of the batch staging queue.
type HDVQueueSnapshot struct {
	Jobs []HDVJob    `json:"jobs"`
	Rows []StagedRow `json:"rows"`
}

// CommitSummary reports the result of saving checked rows + top craft ROI preview.
type CommitSummary struct {
	SavedCount int     `json:"saved_count"`
	Server     string  `json:"server"`
	TopCraft   string  `json:"top_craft,omitempty"`
	TopProfit  int64   `json:"top_profit,omitempty"`
	TopROI     float64 `json:"top_roi,omitempty"`
	Message    string  `json:"message"`
}

type queueTask struct {
	jobID          string
	screenshotPath string
	screenshotName string
	server         string
	gd             *data.GameData
	boostNames     map[string]bool
	cropBox        store.HDVCropBox
	extractor      HDVExtractor
}

// HDVQueue manages async batch HDV screenshot processing, deduplication, and Confirm & Save.
type HDVQueue struct {
	svc      *Service
	onChange func(HDVQueueSnapshot)

	mu   sync.Mutex
	seq  atomic.Int64
	jobs []HDVJob
	rows []StagedRow
	ch   chan queueTask
}

// NewHDVQueue starts a background worker for async HDV capture processing.
func NewHDVQueue(svc *Service, onChange func(HDVQueueSnapshot)) *HDVQueue {
	q := &HDVQueue{
		svc:      svc,
		onChange: onChange,
		ch:       make(chan queueTask, 32),
	}
	go q.worker()
	return q
}

func (q *HDVQueue) nextID(prefix string) string {
	n := q.seq.Add(1)
	return fmt.Sprintf("%s-%d", prefix, n)
}

// Enqueue adds a screenshot to the async batch queue and returns the queued job immediately.
func (q *HDVQueue) Enqueue(
	screenshotPath, screenshotName, server string,
	gd *data.GameData,
	boostNames map[string]bool,
	cropBox store.HDVCropBox,
	extractor HDVExtractor,
) HDVJob {
	job := HDVJob{
		ID:             q.nextID("job"),
		ScreenshotName: screenshotName,
		Status:         "queued",
		CreatedAt:      time.Now().UTC().Format(time.RFC3339),
	}

	q.mu.Lock()
	q.jobs = append([]HDVJob{job}, q.jobs...)
	if len(q.jobs) > 25 {
		q.jobs = q.jobs[:25]
	}
	snap := q.snapshotLocked()
	q.mu.Unlock()
	q.emit(snap)

	q.ch <- queueTask{
		jobID:          job.ID,
		screenshotPath: screenshotPath,
		screenshotName: screenshotName,
		server:         server,
		gd:             gd,
		boostNames:     boostNames,
		cropBox:        cropBox,
		extractor:      extractor,
	}
	return job
}

func (q *HDVQueue) worker() {
	for task := range q.ch {
		q.processTask(task)
	}
}

func (q *HDVQueue) processTask(task queueTask) {
	q.updateJob(task.jobID, func(j *HDVJob) {
		j.Status = "processing"
	})

	pngBytes, err := os.ReadFile(task.screenshotPath)
	if err != nil {
		q.updateJob(task.jobID, func(j *HDVJob) {
			j.Status = "error"
			j.Error = fmt.Sprintf("read screenshot: %v", err)
		})
		return
	}

	thumb, _ := vision.ThumbnailBase64(pngBytes, 320)
	q.updateJob(task.jobID, func(j *HDVJob) {
		j.ThumbnailDataURI = thumb
	})

	if task.extractor == nil {
		q.updateJob(task.jobID, func(j *HDVJob) {
			j.Status = "error"
			j.Error = "no vision extractor configured"
		})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	ext, err := task.extractor.ExtractHDV(ctx, pngBytes, task.cropBox)
	if err != nil {
		q.updateJob(task.jobID, func(j *HDVJob) {
			j.Status = "error"
			j.Error = err.Error()
		})
		return
	}

	prevByName := q.loadPrevPrices(task.server)
	staged := buildStagedRows(ext, task.screenshotName, thumb, task.gd, task.boostNames, prevByName)

	q.mu.Lock()
	for _, r := range staged {
		q.mergeRowLocked(r, prevByName)
	}
	for i := range q.jobs {
		if q.jobs[i].ID == task.jobID {
			q.jobs[i].Status = "done"
			q.jobs[i].ViewType = string(ext.ViewType)
			break
		}
	}
	snap := q.snapshotLocked()
	q.mu.Unlock()
	q.emit(snap)
}

func (q *HDVQueue) loadPrevPrices(server string) map[string]store.PriceObservation {
	out := map[string]store.PriceObservation{}
	if q.svc == nil || q.svc.store == nil {
		return out
	}
	obs, err := q.svc.store.LatestPrices(server)
	if err != nil {
		return out
	}
	for _, o := range obs {
		out[strings.ToLower(o.ItemName)] = o
	}
	return out
}

func buildStagedRows(
	ext vision.HDVExtraction,
	sourceName, thumb string,
	gd *data.GameData,
	boostNames map[string]bool,
	prevByName map[string]store.PriceObservation,
) []StagedRow {
	viewType := string(ext.ViewType)

	// Collapse equipment_listings by canonical/normalized item to lowest + 2nd-lowest base price.
	if ext.ViewType == vision.ViewEquipmentListings {
		type eqGroup struct {
			rawName    string
			candidates []MatchCandidate
			prices     []int64
		}
		groups := map[string]*eqGroup{}
		order := []string{}
		for _, it := range ext.Items {
			p := it.UnitPrice
			if p <= 0 {
				p = it.Price1
			}
			if p <= 0 {
				continue
			}
			cands := MatchItem(it.Name, viewType, gd, boostNames)
			key := normalizeName(it.Name)
			if len(cands) > 0 {
				key = fmt.Sprintf("id:%d", cands[0].ItemID)
			}
			g, ok := groups[key]
			if !ok {
				g = &eqGroup{rawName: it.Name, candidates: cands}
				groups[key] = g
				order = append(order, key)
			}
			g.prices = append(g.prices, p)
		}

		out := make([]StagedRow, 0, len(order))
		for _, k := range order {
			g := groups[k]
			sort.Slice(g.prices, func(i, j int) bool { return g.prices[i] < g.prices[j] })
			lowest := g.prices[0]
			var second int64
			if len(g.prices) > 1 {
				second = g.prices[1]
			}
			selID := 0
			selName := g.rawName
			if len(g.candidates) > 0 {
				selID = g.candidates[0].ItemID
				selName = g.candidates[0].ItemName
			}
			var prevPtr *store.PriceObservation
			if p, ok := prevByName[strings.ToLower(selName)]; ok {
				prevPtr = &p
			}
			anoms := CheckPriceAnomalies(lowest, 0, 0, prevPtr)
			out = append(out, StagedRow{
				RowID:             fmt.Sprintf("eq-%s", normalizeName(selName)),
				RawName:           g.rawName,
				SelectedItemID:    selID,
				SelectedItemName:  selName,
				Candidates:        g.candidates,
				ViewType:          viewType,
				Price1:            lowest,
				SecondLowestPrice: second,
				Checked:           !hasHighSeverity(anoms),
				Anomalies:         anoms,
				Sources:           []string{sourceName},
				ThumbnailDataURI:  thumb,
			})
		}
		return out
	}

	// Standard list or lot_detail rows
	out := make([]StagedRow, 0, len(ext.Items))
	for idx, it := range ext.Items {
		p1 := it.Price1
		if p1 <= 0 && it.UnitPrice > 0 {
			p1 = it.UnitPrice
		}
		if p1 <= 0 && it.Price10 <= 0 && it.Price100 <= 0 {
			continue
		}
		cands := MatchItem(it.Name, viewType, gd, boostNames)
		selID := 0
		selName := strings.TrimSpace(it.Name)
		if len(cands) > 0 {
			selID = cands[0].ItemID
			selName = cands[0].ItemName
		}
		var prevPtr *store.PriceObservation
		if p, ok := prevByName[strings.ToLower(selName)]; ok {
			prevPtr = &p
		}
		anoms := CheckPriceAnomalies(p1, it.Price10, it.Price100, prevPtr)
		out = append(out, StagedRow{
			RowID:            fmt.Sprintf("row-%d-%s", idx, normalizeName(selName)),
			RawName:          it.Name,
			SelectedItemID:   selID,
			SelectedItemName: selName,
			Candidates:       cands,
			ViewType:         viewType,
			Price1:           p1,
			Price10:          it.Price10,
			Price100:         it.Price100,
			Checked:          !hasHighSeverity(anoms),
			Anomalies:        anoms,
			Sources:          []string{sourceName},
			ThumbnailDataURI: thumb,
		})
	}
	return out
}

func (q *HDVQueue) mergeRowLocked(incoming StagedRow, prevByName map[string]store.PriceObservation) {
	key := rowMergeKey(incoming)
	for i := range q.rows {
		if rowMergeKey(q.rows[i]) != key {
			continue
		}
		existing := &q.rows[i]
		existing.Price1 = mergePositiveMin(existing.Price1, incoming.Price1)
		existing.Price10 = mergePositiveMin(existing.Price10, incoming.Price10)
		existing.Price100 = mergePositiveMin(existing.Price100, incoming.Price100)
		existing.SecondLowestPrice = mergePositiveMin(existing.SecondLowestPrice, incoming.SecondLowestPrice)
		for _, s := range incoming.Sources {
			if !containsString(existing.Sources, s) {
				existing.Sources = append(existing.Sources, s)
			}
		}
		if existing.ThumbnailDataURI == "" {
			existing.ThumbnailDataURI = incoming.ThumbnailDataURI
		}
		var prevPtr *store.PriceObservation
		if p, ok := prevByName[strings.ToLower(existing.SelectedItemName)]; ok {
			prevPtr = &p
		}
		existing.Anomalies = CheckPriceAnomalies(existing.Price1, existing.Price10, existing.Price100, prevPtr)
		existing.Checked = !hasHighSeverity(existing.Anomalies)
		return
	}
	if incoming.RowID == "" {
		incoming.RowID = q.nextID("row")
	}
	q.rows = append(q.rows, incoming)
}

func rowMergeKey(r StagedRow) string {
	if r.SelectedItemID > 0 {
		return fmt.Sprintf("id:%d", r.SelectedItemID)
	}
	return "name:" + normalizeName(r.SelectedItemName)
}

func mergePositiveMin(a, b int64) int64 {
	if a <= 0 {
		return b
	}
	if b <= 0 {
		return a
	}
	if b < a {
		return b
	}
	return a
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func (q *HDVQueue) updateJob(id string, fn func(*HDVJob)) {
	q.mu.Lock()
	for i := range q.jobs {
		if q.jobs[i].ID == id {
			fn(&q.jobs[i])
			break
		}
	}
	snap := q.snapshotLocked()
	q.mu.Unlock()
	q.emit(snap)
}

func (q *HDVQueue) snapshotLocked() HDVQueueSnapshot {
	jobs := make([]HDVJob, len(q.jobs))
	copy(jobs, q.jobs)
	rows := make([]StagedRow, len(q.rows))
	copy(rows, q.rows)
	return HDVQueueSnapshot{Jobs: jobs, Rows: rows}
}

func (q *HDVQueue) emit(snap HDVQueueSnapshot) {
	if q.onChange != nil {
		q.onChange(snap)
	}
}

// Snapshot returns the current jobs and staged rows.
func (q *HDVQueue) Snapshot() HDVQueueSnapshot {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.snapshotLocked()
}

// UpdateRow updates an inline-edited staged row (item selection, prices, or checkbox) and re-runs anomaly checks.
func (q *HDVQueue) UpdateRow(server string, updated StagedRow) error {
	prevByName := q.loadPrevPrices(server)
	q.mu.Lock()
	defer func() {
		snap := q.snapshotLocked()
		q.mu.Unlock()
		q.emit(snap)
	}()

	for i := range q.rows {
		if q.rows[i].RowID != updated.RowID {
			continue
		}
		q.rows[i].SelectedItemID = updated.SelectedItemID
		q.rows[i].SelectedItemName = strings.TrimSpace(updated.SelectedItemName)
		q.rows[i].Price1 = updated.Price1
		q.rows[i].Price10 = updated.Price10
		q.rows[i].Price100 = updated.Price100
		q.rows[i].Checked = updated.Checked
		var prevPtr *store.PriceObservation
		if p, ok := prevByName[strings.ToLower(q.rows[i].SelectedItemName)]; ok {
			prevPtr = &p
		}
		q.rows[i].Anomalies = CheckPriceAnomalies(updated.Price1, updated.Price10, updated.Price100, prevPtr)
		return nil
	}
	return fmt.Errorf("staged row %q not found", updated.RowID)
}

// Clear empties all staged rows and finished jobs.
func (q *HDVQueue) Clear() {
	q.mu.Lock()
	q.rows = nil
	q.jobs = nil
	snap := q.snapshotLocked()
	q.mu.Unlock()
	q.emit(snap)
}

// CommitSelected persists all checked staged rows to companion.db under server + item_id
// and returns an instant Craft ROI summary for the toast.
func (q *HDVQueue) CommitSelected(server string, gd *data.GameData) (CommitSummary, error) {
	q.mu.Lock()
	var toSave []StagedRow
	var remaining []StagedRow
	for _, r := range q.rows {
		if r.Checked {
			toSave = append(toSave, r)
		} else {
			remaining = append(remaining, r)
		}
	}
	q.mu.Unlock()

	if len(toSave) == 0 {
		return CommitSummary{
			Server:  server,
			Message: "No checked rows to save.",
		}, nil
	}

	saved := 0
	for _, r := range toSave {
		itemID := r.SelectedItemID
		itemName := strings.TrimSpace(r.SelectedItemName)
		if gd != nil && (itemID == 0 || itemName == "") {
			if it, ok := gd.FindItem(itemName); ok {
				itemID = it.ID
				itemName = it.Name
			}
		}
		if itemName == "" {
			continue
		}
		_, err := q.svc.store.AddPriceObservation(store.PriceObservation{
			Server:    server,
			ItemID:    itemID,
			ItemName:  itemName,
			PriceUnit: r.Price1,
			Price10:   r.Price10,
			Price100:  r.Price100,
			Source:    "vision_hdv",
		})
		if err != nil {
			return CommitSummary{}, fmt.Errorf("save %s: %w", itemName, err)
		}
		saved++
	}

	q.mu.Lock()
	q.rows = remaining
	snap := q.snapshotLocked()
	q.mu.Unlock()
	q.emit(snap)

	summary := CommitSummary{
		SavedCount: saved,
		Server:     server,
		Message:    fmt.Sprintf("Saved %d HDV price(s) on %s.", saved, server),
	}

	if gd != nil {
		if crafts, err := q.svc.AnalyzeCrafts(server, gd); err == nil && len(crafts) > 0 {
			for _, c := range crafts {
				if c.MissingPrices == 0 && c.NetProfit > 0 {
					summary.TopCraft = c.ResultName
					summary.TopProfit = c.NetProfit
					summary.TopROI = c.ROIPercent
					summary.Message = fmt.Sprintf("Saved %d price(s) on %s · Top craft: %s (+%d k, %.1f%% ROI)",
						saved, server, c.ResultName, c.NetProfit, c.ROIPercent)
					break
				}
			}
		}
	}

	return summary, nil
}
