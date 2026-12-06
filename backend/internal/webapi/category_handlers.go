package webapi

import (
	"net/http"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
)

func (d *Deps) handleListCategories(w http.ResponseWriter, r *http.Request) {
	dir := ledger.Direction(r.URL.Query().Get("direction"))
	includeDisabled := r.URL.Query().Get("include_disabled") == "1"
	cats, err := d.Ledger.ListCategories(dir, includeDisabled)
	if err != nil {
		writeLedgerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": cats})
}

type categoryBody struct {
	Name    string `json:"name"`
	Sort    *int   `json:"sort"`
	Enabled *bool  `json:"enabled"`
}

func (d *Deps) handleCreateCategory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Direction string `json:"direction"`
		Name      string `json:"name"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	cat, err := d.Ledger.CreateCategory(ledger.Direction(body.Direction), body.Name)
	if err != nil {
		writeLedgerErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, cat)
}

func (d *Deps) handleUpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body categoryBody
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := d.Ledger.UpdateCategory(id, body.Name, body.Sort, body.Enabled); err != nil {
		writeLedgerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (d *Deps) handleDeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := d.Ledger.DeleteCategory(id); err != nil {
		writeLedgerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
