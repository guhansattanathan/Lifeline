package api

import (
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/guhansattanathan/LifelineLB/internal/control/config"
)

type registerRoute func(path, allow string, op operation)

// A resource binds a snapshot collection to the management API. Only editable
// fields are decoded; identifiers, timestamps and derived values are output-only.
type resource[T any] struct {
	items    func(*config.Snapshot) *[]T
	create   func(*config.Snapshot, patch) T
	metadata func(*T) (*string, *time.Time, *time.Time)
	editable func(*T) fields
	// decode handles resources with write-only fields or custom wire formats.
	decode func(*T, patch) error
	enrich func(*T, fields)
	check  func(*T, patch) error
}

func (res resource[T]) register(route registerRoute, path string) {
	route(path, "GET, HEAD, POST", res.collection)
	route(path+"/{id}", "GET, HEAD, PATCH, DELETE", res.item)
}

func (res resource[T]) view(item *T) fields {
	f := res.editable(item).view()
	id, created, updated := res.metadata(item)
	f["id"], f["created_at"], f["updated_at"] = *id, *created, *updated
	if res.enrich != nil {
		res.enrich(item, f)
	}
	return f
}

func (res resource[T]) edit(item *T, input patch) error {
	if res.decode != nil {
		return res.decode(item, input)
	}
	if err := res.editable(item).apply(input); err != nil {
		return err
	}
	if res.check != nil {
		return res.check(item, input)
	}
	return nil
}

func (res resource[T]) collection(s *config.Snapshot, r *http.Request, input patch) (any, error) {
	items := res.items(s)
	if r.Method == "POST" {
		item := res.create(s, input)
		id, created, updated := res.metadata(&item)
		*id = uuid.NewString()
		*created = time.Now().UTC()
		*updated = *created
		if err := res.edit(&item, input); err != nil {
			return nil, err
		}
		*items = append(*items, item)
		return res.view(&item), nil
	}
	out := make([]fields, 0, len(*items))
	for i := range *items {
		out = append(out, res.view(&(*items)[i]))
	}
	return out, nil
}

func (res resource[T]) item(s *config.Snapshot, r *http.Request, input patch) (any, error) {
	items := res.items(s)
	for i := range *items {
		item := &(*items)[i]
		id, _, updated := res.metadata(item)
		if *id != r.PathValue("id") {
			continue
		}
		switch r.Method {
		case "DELETE":
			*items = slices.Delete(*items, i, i+1)
			return nil, nil
		case "PATCH":
			if err := res.edit(item, input); err != nil {
				return nil, err
			}
			*updated = time.Now().UTC()
		}
		return res.view(item), nil
	}
	return nil, errMissing
}
