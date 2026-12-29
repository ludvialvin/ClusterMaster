// CRUD template cluster untuk deploy cepat.
package engine

import (
	"strings"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TemplateInput adalah data pembuatan template.
type TemplateInput struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Topology  string   `json:"topology"`
	Version   string   `json:"version"`
	Mode      string   `json:"mode"`
	NodeNames []string `json:"node_names"`
}

// ListTemplates mengembalikan semua template cluster.
func (e *Engine) ListTemplates() []*model.ClusterTemplate {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]*model.ClusterTemplate, 0, len(e.st.Templates))
	for _, t := range e.st.Templates {
		out = append(out, cloneJSON(t))
	}
	return out
}

// GetTemplate mengembalikan satu template atau nil.
func (e *Engine) GetTemplate(id string) *model.ClusterTemplate {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneJSON(e.findTemplateLocked(id))
}

func (e *Engine) findTemplateLocked(id string) *model.ClusterTemplate {
	for _, t := range e.st.Templates {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// CreateTemplate menyimpan template baru.
func (e *Engine) CreateTemplate(in TemplateInput) (*model.ClusterTemplate, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, e.errT("err.template_name_required")
	}
	if len(name) > 64 {
		return nil, e.errT("err.template_name_too_long")
	}
	for _, t := range e.st.Templates {
		if strings.EqualFold(t.Name, name) {
			return nil, e.errfT("err.template_name_taken", name)
		}
	}
	typ := strings.TrimSpace(in.Type)
	if typ == "" {
		typ = model.TypeReplication
	}
	if typ != model.TypeReplication && typ != model.TypeGroupReplication {
		return nil, e.errT("err.type_invalid")
	}
	topo := strings.TrimSpace(in.Topology)
	if topo == "" {
		if typ == model.TypeGroupReplication {
			topo = model.TopologySinglePrimary
		} else {
			topo = model.TopologyAsync
		}
	}
	mode := strings.TrimSpace(in.Mode)
	if mode == "" {
		mode = model.ModeSandbox
	}
	version := strings.TrimSpace(in.Version)
	if version == "" {
		version = e.st.Settings.DefaultVersion
	}

	now := time.Now()
	t := &model.ClusterTemplate{
		ID: newID("tpl"), Name: name, Type: typ, Topology: topo,
		Version: version, Mode: mode, NodeNames: append([]string{}, in.NodeNames...),
		NodeCount: len(in.NodeNames), CreatedAt: now, UpdatedAt: now,
	}
	if t.NodeCount == 0 {
		t.NodeCount = 1
	}
	e.st.Templates = append(e.st.Templates, t)
	e.saveLocked()
	return cloneJSON(t), nil
}

// UpdateTemplate mengubah template yang ada.
func (e *Engine) UpdateTemplate(id string, in TemplateInput) (*model.ClusterTemplate, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	t := e.findTemplateLocked(id)
	if t == nil {
		return nil, e.errT("err.template_not_found")
	}
	if name := strings.TrimSpace(in.Name); name != "" {
		if len(name) > 64 {
			return nil, e.errT("err.template_name_too_long")
		}
		t.Name = name
	}
	if typ := strings.TrimSpace(in.Type); typ != "" {
		if typ != model.TypeReplication && typ != model.TypeGroupReplication {
			return nil, e.errT("err.type_invalid")
		}
		t.Type = typ
	}
	if topo := strings.TrimSpace(in.Topology); topo != "" {
		t.Topology = topo
	}
	if v := strings.TrimSpace(in.Version); v != "" {
		t.Version = v
	}
	if m := strings.TrimSpace(in.Mode); m != "" {
		t.Mode = m
	}
	if in.NodeNames != nil {
		t.NodeNames = append([]string{}, in.NodeNames...)
		t.NodeCount = len(in.NodeNames)
		if t.NodeCount == 0 {
			t.NodeCount = 1
		}
	}
	t.UpdatedAt = time.Now()
	e.saveLocked()
	return cloneJSON(t), nil
}

// DeleteTemplate menghapus template.
func (e *Engine) DeleteTemplate(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, t := range e.st.Templates {
		if t.ID == id {
			e.st.Templates = append(e.st.Templates[:i], e.st.Templates[i+1:]...)
			e.saveLocked()
			return nil
		}
	}
	return e.errT("err.template_not_found")
}
