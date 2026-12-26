package api

import "net/http"

// createOwnSchool cria um espaço para uma escola que não usa o app.
func createOwnSchool(r *request) (any, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	name, err := text("name", in.Name)
	if err != nil {
		return nil, err
	}
	id, err := r.q.CreateOwnSchool(r.Context(), name)
	return created{map[string]any{"id": id}}, err
}

func deleteOwnSchool(r *request) (any, error) {
	if err := r.admin(); err != nil {
		return nil, err
	}
	ids, err := r.q.DeleteOwnSchool(r.Context())
	if err == nil && len(ids) == 0 {
		err = apiError{http.StatusConflict, "só se apaga uma escola própria e sem turmas, nem arquivadas"}
	}
	return nil, err
}
