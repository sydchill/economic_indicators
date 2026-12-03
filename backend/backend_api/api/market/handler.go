package market

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/uptrace/bun"
)

type Handler struct{ db *bun.DB }

func NewHandler(db *bun.DB) *Handler { return &Handler{db: db} }

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/assets", h.ListAssets)
	r.Get("/assets/{code}", h.GetAsset)
	r.Get("/pairs", h.ListPairs)
	r.Get("/pairs/{symbol}", h.GetPair)
	r.Get("/scores/history", h.GetScoreHistory)
	r.Get("/pairs/history", h.GetPairScoreHistory)
	return r
}

// ---------------------------------------------------------------
// Pair score history (time-series per pair)
// ---------------------------------------------------------------

type PairHistoryPoint struct {
	ScoredAt     string  `json:"scored_at"`
	BaseScore    float64 `json:"base_score"`
	QuoteScore   float64 `json:"quote_score"`
	Differential float64 `json:"differential"`
	Bucket       string  `json:"bucket"`
}

type PairScoreHistory struct {
	Symbol        string             `json:"symbol"`
	BaseCurrency  string             `json:"base_currency"`
	QuoteCurrency string             `json:"quote_currency"`
	History       []PairHistoryPoint `json:"history"`
}

// GET /api/market/pairs/history
//
// Returns the full differential time series for every pair that has at
// least one row in market.pair_scores. Query params:
//   ?days=30        — limit to the last N days (default: all)
//   ?currency=EUR   — filter to pairs where either side matches
func (h *Handler) GetPairScoreHistory(w http.ResponseWriter, r *http.Request) {
	type row struct {
		Symbol        string    `bun:"symbol"`
		BaseCurrency  string    `bun:"base_currency"`
		QuoteCurrency string    `bun:"quote_currency"`
		ScoredAt      time.Time `bun:"scored_at"`
		BaseScore     float64   `bun:"base_score"`
		QuoteScore    float64   `bun:"quote_score"`
		Differential  float64   `bun:"differential"`
		Bucket        string    `bun:"bucket"`
	}

	q := `
		SELECT p.symbol, p.base_currency, p.quote_currency,
		       ps.scored_at, ps.base_score, ps.quote_score,
		       ps.differential, ps.bucket
		FROM market.pair_scores ps
		JOIN market.pairs p ON p.id = ps.pair_id
	`

	args := []interface{}{}
	where := []string{}
	if daysStr := r.URL.Query().Get("days"); daysStr != "" {
		if days, err := strconv.Atoi(daysStr); err == nil && days > 0 {
			where = append(where, "ps.scored_at >= NOW() - INTERVAL '? days'")
			args = append(args, days)
		}
	}
	if ccy := r.URL.Query().Get("currency"); ccy != "" {
		where = append(where, "(p.base_currency = ? OR p.quote_currency = ?)")
		args = append(args, ccy, ccy)
	}
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY p.symbol, ps.scored_at ASC"

	var rows []row
	if err := h.db.NewRaw(q, args...).Scan(r.Context(), &rows); err != nil {
		writeError(w, 500, err.Error())
		return
	}

	grouped := make(map[string]*PairScoreHistory)
	order := make([]string, 0)
	for _, rw := range rows {
		ph, ok := grouped[rw.Symbol]
		if !ok {
			ph = &PairScoreHistory{
				Symbol:        rw.Symbol,
				BaseCurrency:  rw.BaseCurrency,
				QuoteCurrency: rw.QuoteCurrency,
				History:       make([]PairHistoryPoint, 0),
			}
			grouped[rw.Symbol] = ph
			order = append(order, rw.Symbol)
		}
		ph.History = append(ph.History, PairHistoryPoint{
			ScoredAt:     rw.ScoredAt.UTC().Format("2006-01-02"),
			BaseScore:    rw.BaseScore,
			QuoteScore:   rw.QuoteScore,
			Differential: rw.Differential,
			Bucket:       rw.Bucket,
		})
	}

	out := make([]*PairScoreHistory, 0, len(order))
	for _, sym := range order {
		out = append(out, grouped[sym])
	}
	writeJSON(w, 200, out)
}

// ---------------------------------------------------------------
// Score history (time-series per asset)
// ---------------------------------------------------------------

// ScoreHistoryPoint is one data point for one asset at one date.

// ---------------------------------------------------------------
// Asset scores
// ---------------------------------------------------------------

type ScoreHistoryPoint struct {
	ScoredAt       string  `json:"scored_at"`
	CompositeScore float64 `json:"composite_score"`
	Bucket         string  `json:"bucket"`
}

// AssetScoreHistory groups all history points for one asset.
type AssetScoreHistory struct {
	Code     string              `json:"code"`
	Name     string              `json:"name"`
	Category string              `json:"category"`
	Currency string              `json:"currency,omitempty"`
	History  []ScoreHistoryPoint `json:"history"`
}

// GET /api/market/scores/history
//
// Returns the full composite-score time series for every asset that has
// at least one score row. Query params:
//   ?days=30   — limit to the last N days (default: all)
//   ?class=currency — filter by asset class (optional)
func (h *Handler) GetScoreHistory(w http.ResponseWriter, r *http.Request) {
	type row struct {
		Code           string  `bun:"code"`
		Name           string  `bun:"name"`
		Category       string  `bun:"category"`
		Currency       *string `bun:"currency"`
		ScoredAt       string  `bun:"scored_at"`
		CompositeScore float64 `bun:"composite_score"`
		Bucket         string  `bun:"bucket"`
	}

	q := `
		SELECT a.code, a.name, a.category, a.currency,
		       s.scored_at, s.composite_score, s.bucket
		FROM market.asset_scores s
		JOIN market.assets a ON a.id = s.asset_id
	`

	args := []interface{}{}
	where := []string{}
	if daysStr := r.URL.Query().Get("days"); daysStr != "" {
		if days, err := strconv.Atoi(daysStr); err == nil && days > 0 {
			where = append(where, "s.scored_at >= NOW() - INTERVAL '? days'")
			args = append(args, days)
		}
	}
	if class := r.URL.Query().Get("class"); class != "" {
		where = append(where, "a.category = ?")
		args = append(args, class)
	}
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY a.code, s.scored_at ASC"

	var rows []row
	if err := h.db.NewRaw(q, args...).Scan(r.Context(), &rows); err != nil {
		writeError(w, 500, err.Error())
		return
	}

	// Group by asset code
	grouped := make(map[string]*AssetScoreHistory)
	order := make([]string, 0)
	for _, rw := range rows {
		ah, ok := grouped[rw.Code]
		if !ok {
			ah = &AssetScoreHistory{
				Code:     rw.Code,
				Name:     rw.Name,
				Category: rw.Category,
				History:  make([]ScoreHistoryPoint, 0),
			}
			if rw.Currency != nil {
				ah.Currency = *rw.Currency
			}
			grouped[rw.Code] = ah
			order = append(order, rw.Code)
		}
		ah.History = append(ah.History, ScoreHistoryPoint{
			ScoredAt:       rw.ScoredAt,
			CompositeScore: rw.CompositeScore,
			Bucket:         rw.Bucket,
		})
	}

	out := make([]*AssetScoreHistory, 0, len(order))
	for _, code := range order {
		out = append(out, grouped[code])
	}
	writeJSON(w, 200, out)
}

// AssetScoreView carries the aggregate score AND the full drill-down
// (category_scores + category_inputs) so the screen can render
// "why did USD score +45.6?" without an extra request.
type AssetScoreView struct {
	Code           string          `json:"code"`
	Name           string          `json:"name"`
	Category       string          `json:"category"`
	Currency       string          `json:"currency,omitempty"`
	CompositeScore *float64        `json:"composite_score"`
	Bucket         *string         `json:"bucket"`
	ScoredAt       *string         `json:"scored_at"`
	CategoryScores json.RawMessage `json:"category_scores,omitempty"`
	CategoryInputs json.RawMessage `json:"category_inputs,omitempty"`
	HasScore       bool            `json:"has_score"`
}

// GET /api/market/assets
// Every asset, joined with its latest score. Un-scored assets return
// has_score=false with null composite_score/bucket.
func (h *Handler) ListAssets(w http.ResponseWriter, r *http.Request) {
	type row struct {
		Code           string          `bun:"code"`
		Name           string          `bun:"name"`
		Category       string          `bun:"category"`
		Currency       *string         `bun:"currency"`
		CompositeScore *float64        `bun:"composite_score"`
		Bucket         *string         `bun:"bucket"`
		ScoredAt       *time.Time      `bun:"scored_at"`
		CategoryScores json.RawMessage `bun:"category_scores"`
		CategoryInputs json.RawMessage `bun:"category_inputs"`
	}

	var rows []row
	err := h.db.NewRaw(`
		SELECT a.code, a.name, a.category, a.currency,
		       s.composite_score, s.bucket, s.scored_at,
		       s.category_scores, s.category_inputs
		FROM market.assets a
		LEFT JOIN LATERAL (
			SELECT composite_score, bucket, scored_at, category_scores, category_inputs
			FROM market.asset_scores
			WHERE asset_id = a.id
			ORDER BY scored_at DESC
			LIMIT 1
		) s ON TRUE
		ORDER BY COALESCE(s.composite_score, 0) DESC, a.code
	`).Scan(r.Context(), &rows)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}

	out := make([]AssetScoreView, 0, len(rows))
	for _, rw := range rows {
		v := AssetScoreView{
			Code:           rw.Code,
			Name:           rw.Name,
			Category:       rw.Category,
			CompositeScore: rw.CompositeScore,
			Bucket:         rw.Bucket,
			CategoryScores: rw.CategoryScores,
			CategoryInputs: rw.CategoryInputs,
			HasScore:       rw.CompositeScore != nil,
		}
		if rw.Currency != nil {
			v.Currency = *rw.Currency
		}
		if rw.ScoredAt != nil {
			s := rw.ScoredAt.UTC().Format("2006-01-02")
			v.ScoredAt = &s
		}
		out = append(out, v)
	}
	writeJSON(w, 200, out)
}

// GET /api/market/assets/{code}
func (h *Handler) GetAsset(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	type row struct {
		Code           string          `bun:"code"`
		Name           string          `bun:"name"`
		Category       string          `bun:"category"`
		Currency       *string         `bun:"currency"`
		CompositeScore *float64        `bun:"composite_score"`
		Bucket         *string         `bun:"bucket"`
		ScoredAt       *time.Time      `bun:"scored_at"`
		CategoryScores json.RawMessage `bun:"category_scores"`
		CategoryInputs json.RawMessage `bun:"category_inputs"`
	}

	var rw row
	err := h.db.NewRaw(`
		SELECT a.code, a.name, a.category, a.currency,
		       s.composite_score, s.bucket, s.scored_at,
		       s.category_scores, s.category_inputs
		FROM market.assets a
		LEFT JOIN LATERAL (
			SELECT composite_score, bucket, scored_at, category_scores, category_inputs
			FROM market.asset_scores
			WHERE asset_id = a.id
			ORDER BY scored_at DESC
			LIMIT 1
		) s ON TRUE
		WHERE a.code = ?
	`, code).Scan(r.Context(), &rw)
	if err != nil {
		writeError(w, 404, "asset not found")
		return
	}

	v := AssetScoreView{
		Code:           rw.Code,
		Name:           rw.Name,
		Category:       rw.Category,
		CompositeScore: rw.CompositeScore,
		Bucket:         rw.Bucket,
		CategoryScores: rw.CategoryScores,
		CategoryInputs: rw.CategoryInputs,
		HasScore:       rw.CompositeScore != nil,
	}
	if rw.Currency != nil {
		v.Currency = *rw.Currency
	}
	if rw.ScoredAt != nil {
		s := rw.ScoredAt.UTC().Format("2006-01-02")
		v.ScoredAt = &s
	}
	writeJSON(w, 200, v)
}

// ---------------------------------------------------------------
// Pair scores
// ---------------------------------------------------------------

type PairScoreView struct {
	Symbol        string   `json:"symbol"`
	BaseCurrency  string   `json:"base_currency"`
	QuoteCurrency string   `json:"quote_currency"`
	BaseScore     *float64 `json:"base_score"`
	QuoteScore    *float64 `json:"quote_score"`
	Differential  *float64 `json:"differential"`
	Bucket        *string  `json:"bucket"`
	ScoredAt      *string  `json:"scored_at"`
	HasScore      bool     `json:"has_score"`
}

// GET /api/market/pairs?currency=EUR
// All pairs with their latest differential. Optional ?currency= filter
// narrows to pairs where either side matches.
func (h *Handler) ListPairs(w http.ResponseWriter, r *http.Request) {
	type row struct {
		Symbol        string     `bun:"symbol"`
		BaseCurrency  string     `bun:"base_currency"`
		QuoteCurrency string     `bun:"quote_currency"`
		BaseScore     *float64   `bun:"base_score"`
		QuoteScore    *float64   `bun:"quote_score"`
		Differential  *float64   `bun:"differential"`
		Bucket        *string    `bun:"bucket"`
		ScoredAt      *time.Time `bun:"scored_at"`
	}

	const sqlBase = `
		SELECT p.symbol, p.base_currency, p.quote_currency,
		       ps.base_score, ps.quote_score, ps.differential, ps.bucket, ps.scored_at
		FROM market.pairs p
		LEFT JOIN LATERAL (
			SELECT base_score, quote_score, differential, bucket, scored_at
			FROM market.pair_scores
			WHERE pair_id = p.id
			ORDER BY scored_at DESC
			LIMIT 1
		) ps ON TRUE
	`

	var rows []row
	ccy := r.URL.Query().Get("currency")
	var err error
	if ccy != "" {
		err = h.db.NewRaw(sqlBase+`
			WHERE p.base_currency = ? OR p.quote_currency = ?
			ORDER BY COALESCE(ps.differential, 0) DESC, p.symbol
		`, ccy, ccy).Scan(r.Context(), &rows)
	} else {
		err = h.db.NewRaw(sqlBase+`
			ORDER BY COALESCE(ps.differential, 0) DESC, p.symbol
		`).Scan(r.Context(), &rows)
	}
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}

	out := make([]PairScoreView, 0, len(rows))
	for _, rw := range rows {
		v := PairScoreView{
			Symbol:        rw.Symbol,
			BaseCurrency:  rw.BaseCurrency,
			QuoteCurrency: rw.QuoteCurrency,
			BaseScore:     rw.BaseScore,
			QuoteScore:    rw.QuoteScore,
			Differential:  rw.Differential,
			Bucket:        rw.Bucket,
			HasScore:      rw.Differential != nil,
		}
		if rw.ScoredAt != nil {
			s := rw.ScoredAt.UTC().Format("2006-01-02")
			v.ScoredAt = &s
		}
		out = append(out, v)
	}
	writeJSON(w, 200, out)
}

// GET /api/market/pairs/{symbol}
func (h *Handler) GetPair(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")

	type row struct {
		Symbol        string     `bun:"symbol"`
		BaseCurrency  string     `bun:"base_currency"`
		QuoteCurrency string     `bun:"quote_currency"`
		BaseScore     *float64   `bun:"base_score"`
		QuoteScore    *float64   `bun:"quote_score"`
		Differential  *float64   `bun:"differential"`
		Bucket        *string    `bun:"bucket"`
		ScoredAt      *time.Time `bun:"scored_at"`
	}

	var rw row
	err := h.db.NewRaw(`
		SELECT p.symbol, p.base_currency, p.quote_currency,
		       ps.base_score, ps.quote_score, ps.differential, ps.bucket, ps.scored_at
		FROM market.pairs p
		LEFT JOIN LATERAL (
			SELECT base_score, quote_score, differential, bucket, scored_at
			FROM market.pair_scores
			WHERE pair_id = p.id
			ORDER BY scored_at DESC
			LIMIT 1
		) ps ON TRUE
		WHERE p.symbol = ?
	`, symbol).Scan(r.Context(), &rw)
	if err != nil {
		writeError(w, 404, "pair not found")
		return
	}

	v := PairScoreView{
		Symbol:        rw.Symbol,
		BaseCurrency:  rw.BaseCurrency,
		QuoteCurrency: rw.QuoteCurrency,
		BaseScore:     rw.BaseScore,
		QuoteScore:    rw.QuoteScore,
		Differential:  rw.Differential,
		Bucket:        rw.Bucket,
		HasScore:      rw.Differential != nil,
	}
	if rw.ScoredAt != nil {
		s := rw.ScoredAt.UTC().Format("2006-01-02")
		v.ScoredAt = &s
	}
	writeJSON(w, 200, v)
}

// ---------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
