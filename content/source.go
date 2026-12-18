package content

import "context"

type (
	Source interface {
		Get(ctx context.Context) (Entry, error)
		List(ctx context.Context, info *ContentQueryInfo) ([]Entry, error)
	}

	ContentQueryInfo struct {
		Type   string
		Local  string
		Limit  int
		Offset int
	}
)
