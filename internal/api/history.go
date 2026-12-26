package api

import (
	"strconv"

	"app-professores/internal/store"
)

const historyPage = 20 // a consulta pede mais uma, para saber se há mais

// listHistory devolve as mudanças na escola, 20 de cada vez. ?before= é o id da
// última que já se viu.
func listHistory(r *request) (any, error) {
	if err := r.admin(); err != nil {
		return nil, err
	}
	var before int64
	if s := r.URL.Query().Get("before"); s != "" {
		var err error
		if before, err = strconv.ParseInt(s, 10, 64); err != nil || before < 1 {
			return nil, invalid("before inválido")
		}
	}
	items, err := r.q.ListHistory(r.Context(), before)
	if err != nil {
		return nil, err
	}
	more := len(items) > historyPage
	if more {
		items = items[:historyPage]
	}
	return struct {
		Items []store.ListHistoryRow `json:"items"`
		More  bool                   `json:"more"`
	}{items, more}, nil
}
