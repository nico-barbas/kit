package content

import (
	"context"
	"errors"
)

type (
	Source interface {
		Get(ctx context.Context, kind DocumentKind, slug string, locale string) (DocumentQueryResult, error)
		List(ctx context.Context, info *DocumentQueryInfo) ([]DocumentQueryResult, error)
	}

	// TODO
	Store interface{}

	DocumentQueryInfo struct {
		Type   string
		Local  string
		Limit  int
		Offset int
	}

	DocumentQueryResult struct {
		Document Document
		Version  DocumentVersion
	}
)

var (
	ErrInvalidSourceCreateInfo = errors.New("invalid source create info")
	ErrInvalidDocumentKind     = errors.New("invalid document kind")
)
