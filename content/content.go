package content

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nico-barbas/kit/core"
)

var (
	PluginManifest = core.PluginManifest{
		Name:         "content",
		Version:      "0.0.1-a",
		Dependencies: []string{},
	}
)

type (
	Entry struct {
		ID        string    `db:"id" json:"id"`
		Kind      EntryKind `db:"kind" json:"kind"`
		Slug      string    `db:"slug" json:"slug"`
		Metadata  Metadata  `db:"metadata" json:"metadata"`
		Body      Body      `db:"body" json:"body"`
		Draft     bool      `db:"draft" json:"draft"`
		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	// NOTE(nico): I might move it to a free form string
	// but I usually prefer strong types
	EntryKind int

	Metadata struct {
		Fields []Field
	}

	Field struct {
		Key   string
		Value string
	}

	// Neutral AST
	Body struct{}
)

const (
	EntryKindInvalid EntryKind = iota
	EntryKindArticle
)

func (b Body) Value() (driver.Value, error) {
	return json.Marshal(b)
}

func (b *Body) Scan(src any) error {
	switch v := src.(type) {
	case []byte:
		return json.Unmarshal(v, b)
	case string:
		return json.Unmarshal([]byte(v), b)
	case nil:
		*b = Body{}
		return nil
	}

	return fmt.Errorf("content: cannot scan %T into Body", src)
}
