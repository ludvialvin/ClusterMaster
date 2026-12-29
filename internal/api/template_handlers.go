// Endpoint CRUD template cluster.
package api

import (
	"errors"
	"net/http"

	"github.com/clustermaster/clustermaster/internal/engine"
	"github.com/clustermaster/clustermaster/internal/model"
)

// apiListTemplates mengembalikan semua template cluster.
func (s *Server) apiListTemplates(w http.ResponseWriter, r *http.Request) {
	list := s.eng.ListTemplates()
	if list == nil {
		list = []*model.ClusterTemplate{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": list})
}

// apiGetTemplate mengembalikan satu template.
func (s *Server) apiGetTemplate(w http.ResponseWriter, r *http.Request) {
	t := s.eng.GetTemplate(r.PathValue("id"))
	if t == nil {
		writeError(w, http.StatusNotFound, errors.New("template tidak ditemukan"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"template": t})
}

// apiCreateTemplate membuat template baru.
func (s *Server) apiCreateTemplate(w http.ResponseWriter, r *http.Request) {
	var in engine.TemplateInput
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	t, err := s.eng.CreateTemplate(in)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"template": t})
}

// apiUpdateTemplate mengubah template.
func (s *Server) apiUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	var in engine.TemplateInput
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	t, err := s.eng.UpdateTemplate(r.PathValue("id"), in)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"template": t})
}

// apiDeleteTemplate menghapus template.
func (s *Server) apiDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	if err := s.eng.DeleteTemplate(r.PathValue("id")); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
