package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	sqlcdb "exchange/internal/database/sqlc"
)

// Kline is a single candlestick returned to the client.
type Kline struct {
	Open   float64   `json:"open"`
	High   float64   `json:"high"`
	Low    float64   `json:"low"`
	Close  float64   `json:"close"`
	Volume float64   `json:"volume"`
	End    time.Time `json:"end"`
}

// HandleGetKlines returns candlesticks from the klines_* materialized views.
// GET /api/v1/klines?market=&interval=1m|1h|1w&startTime=&endTime=
func (h *Handler) HandleGetKlines(c *gin.Context) {
	market := c.Query("market")
	interval := c.Query("interval")

	if market == "" {
		WriteError(c, http.StatusBadRequest, "market query parameter is required")
		return
	}
	if interval != "1m" && interval != "1h" && interval != "1w" {
		WriteError(c, http.StatusBadRequest, "interval must be one of: 1m, 1h, 1w")
		return
	}

	startSecs, err := strconv.ParseInt(c.Query("startTime"), 10, 64)
	if err != nil {
		WriteError(c, http.StatusBadRequest, "startTime must be a unix timestamp in seconds")
		return
	}
	endSecs, err := strconv.ParseInt(c.Query("endTime"), 10, 64)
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
	marketParam := pgtype.Text{String: market, Valid: true}

	var klines []Kline
	switch interval {
	case "1m":
		rows, err := h.DB.Queries.GetKlines1m(ctx, sqlcdb.GetKlines1mParams{Market: marketParam, Bucket: start, Bucket_2: end})
		if err != nil {
			WriteError(c, http.StatusInternalServerError, err.Error())
			return
		}
		klines = collectKlines(rows, func(r sqlcdb.GetKlines1mRow) Kline {
			return newKline(r.Bucket, r.Open, r.High, r.Low, r.Close, r.Volume)
		})
	case "1h":
		rows, err := h.DB.Queries.GetKlines1h(ctx, sqlcdb.GetKlines1hParams{Market: marketParam, Bucket: start, Bucket_2: end})
		if err != nil {
			WriteError(c, http.StatusInternalServerError, err.Error())
			return
		}
		klines = collectKlines(rows, func(r sqlcdb.GetKlines1hRow) Kline {
			return newKline(r.Bucket, r.Open, r.High, r.Low, r.Close, r.Volume)
		})
	case "1w":
		rows, err := h.DB.Queries.GetKlines1w(ctx, sqlcdb.GetKlines1wParams{Market: marketParam, Bucket: start, Bucket_2: end})
		if err != nil {
			WriteError(c, http.StatusInternalServerError, err.Error())
			return
		}
		klines = collectKlines(rows, func(r sqlcdb.GetKlines1wRow) Kline {
			return newKline(r.Bucket, r.Open, r.High, r.Low, r.Close, r.Volume)
		})
	}

	WriteJSON(c, http.StatusOK, klines)
}

func newKline(bucket pgtype.Timestamptz, open, high, low, close, volume float64) Kline {
	return Kline{Open: open, High: high, Low: low, Close: close, Volume: volume, End: bucket.Time}
}

func collectKlines[T any](rows []T, convert func(T) Kline) []Kline {
	klines := make([]Kline, 0, len(rows))
	for _, row := range rows {
		klines = append(klines, convert(row))
	}
	return klines
}
