package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	sqlcdb "exchange/internal/database/sqlc"
)

// Route: GET /api/v1/klines?market=&interval=&startTime=&endTime=
// Reads the klines_* materialized views (see db/migrations/00003).
//
// Only columns that exist in the views are returned (open, high, low,
// close, volume, end); results are scoped to ?market=.

// Kline is a single candlestick returned to the client.
type Kline struct {
	Close  float64   `json:"close"`
	End    time.Time `json:"end"`
	High   float64   `json:"high"`
	Low    float64   `json:"low"`
	Open   float64   `json:"open"`
	Volume float64   `json:"volume"`
}

// HandleGetKlines handles GET /api/v1/klines.
func (h *Handler) HandleGetKlines(c *gin.Context) {
	market := c.Query("market")
	interval := c.Query("interval")
	startTimeRaw := c.Query("startTime")
	endTimeRaw := c.Query("endTime")

	if market == "" {
		WriteError(c, http.StatusBadRequest, "market query parameter is required")
		return
	}

	startSecs, err := strconv.ParseInt(startTimeRaw, 10, 64)
	if err != nil {
		WriteError(c, http.StatusBadRequest, "startTime must be a unix timestamp in seconds")
		return
	}
	endSecs, err := strconv.ParseInt(endTimeRaw, 10, 64)
	if err != nil {
		WriteError(c, http.StatusBadRequest, "endTime must be a unix timestamp in seconds")
		return
	}

	if h.DB == nil || h.DB.Queries == nil {
		WriteError(c, http.StatusServiceUnavailable, "database unavailable")
		return
	}

	ctx := c.Request.Context()
	start := pgtype.Timestamptz{Time: time.Unix(startSecs, 0).UTC(), Valid: true}
	end := pgtype.Timestamptz{Time: time.Unix(endSecs, 0).UTC(), Valid: true}
	mkt := pgtype.Text{String: market, Valid: true}

	out := make([]Kline, 0)
	switch interval {
	case "1m":
		rows, err := h.DB.Queries.GetKlines1m(ctx, sqlcdb.GetKlines1mParams{Market: mkt, Bucket: start, Bucket_2: end})
		if err != nil {
			WriteError(c, http.StatusInternalServerError, err.Error())
			return
		}
		for _, r := range rows {
			out = append(out, Kline{Close: r.Close, End: r.Bucket.Time, High: r.High, Low: r.Low, Open: r.Open, Volume: r.Volume})
		}
	case "1h":
		rows, err := h.DB.Queries.GetKlines1h(ctx, sqlcdb.GetKlines1hParams{Market: mkt, Bucket: start, Bucket_2: end})
		if err != nil {
			WriteError(c, http.StatusInternalServerError, err.Error())
			return
		}
		for _, r := range rows {
			out = append(out, Kline{Close: r.Close, End: r.Bucket.Time, High: r.High, Low: r.Low, Open: r.Open, Volume: r.Volume})
		}
	case "1w":
		rows, err := h.DB.Queries.GetKlines1w(ctx, sqlcdb.GetKlines1wParams{Market: mkt, Bucket: start, Bucket_2: end})
		if err != nil {
			WriteError(c, http.StatusInternalServerError, err.Error())
			return
		}
		for _, r := range rows {
			out = append(out, Kline{Close: r.Close, End: r.Bucket.Time, High: r.High, Low: r.Low, Open: r.Open, Volume: r.Volume})
		}
	default:
		WriteError(c, http.StatusBadRequest, "invalid interval")
		return
	}

	WriteJSON(c, http.StatusOK, out)
}
