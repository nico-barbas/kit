package webflow

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/nico-barbas/kit/content"
	"github.com/nico-barbas/kit/content/parsers/html"
	"github.com/nico-barbas/kit/types"
)

// TODO(nico): Provide a caching abstraction (raw ram, redis, db) and policy to prevent
// pegging the endpoints and hit the limits

// NOTE(nico): Parameterized base url to prevent any future issues. Webflow is
// pretty stable but you never know
type (
	Source struct {
		logger                   *slog.Logger
		baseURL                  string
		siteID                   string
		secretToken              string
		documentKindLookup       content.DocumentKindLookup
		externalCollectionLookup map[content.DocumentKind]collection

		client *http.Client
	}

	SourceCreateInfo struct {
		Logger             *slog.Logger
		BaseURL            string
		SiteID             string
		SecretToken        string
		DocumentKindLookup content.DocumentKindLookup
	}

	collection struct {
		ID           string    `json:"id"`
		DisplayName  string    `json:"displayName"`
		SingularName string    `json:"singularName"`
		Slug         string    `json:"slug"`
		CreatedOn    time.Time `json:"createdOn"`
		LastUpdated  time.Time `json:"lastUpdated"`
	}

	item struct {
		ID            string               `json:"id"`
		CMSLocaleID   types.Option[string] `json:"cmsLocaleId"`
		LastPublished time.Time            `json:"lastPublished"`
		LastUpdated   time.Time            `json:"lastUpdated"`
		CreatedOn     time.Time            `json:"createdOn"`
		IsArchived    bool                 `json:"isArchived"`
		IsDraft       bool                 `json:"isDraft"`
		FieldData     map[string]any       `json:"fieldData"`
	}

	itemQueryResult struct {
		Items      []item `json:"items"`
		Pagination struct {
			Limit  int `json:"limit"`
			Offset int `json:"offset"`
			Total  int `json:"total"`
		} `json:"pagination"`
	}
)

var (
	fallbackBaseUrl = "https://api.webflow.com/v2"
)

func NewSource(info *SourceCreateInfo) (*Source, error) {
	if info == nil {
		return nil, content.ErrInvalidSourceCreateInfo
	}

	if len(info.SiteID) == 0 || len(info.SecretToken) == 0 {
		return nil, content.ErrInvalidSourceCreateInfo
	}

	s := &Source{
		logger:                   info.Logger,
		baseURL:                  info.BaseURL,
		siteID:                   info.SiteID,
		secretToken:              info.SecretToken,
		documentKindLookup:       info.DocumentKindLookup,
		externalCollectionLookup: make(map[content.DocumentKind]collection, len(info.DocumentKindLookup)),
		client:                   &http.Client{},
	}

	if len(s.baseURL) == 0 {
		s.baseURL = fallbackBaseUrl
	}

	if s.logger == nil {
		s.logger = slog.Default()
	}

	if err := s.DiscoverCollections(); err != nil {
		return nil, err
	}

	return s, nil
}

func (s *Source) DiscoverCollections() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	collections, err := s.ListCollections(ctx)
	if err != nil {
		return err
	}

	for _, collection := range collections {
		documentSchema, exist := s.documentKindLookup[collection.Slug]
		if !exist {
			slog.Warn("unknown collection", "name", collection.Slug)
			continue
		}

		if err := documentSchema.Validate(); err != nil {
			return err
		}

		s.externalCollectionLookup[documentSchema.Kind] = collection
	}

	return nil
}

func (s *Source) ListCollections(ctx context.Context) ([]collection, error) {
	url := fmt.Sprintf("%s/sites/%s/collections", s.baseURL, s.siteID)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("webflow content source list collections: %w", err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.secretToken))

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("webflow content source list collections: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"webflow content source list get collection resp status not OK: %q", resp.Status,
		)
	}

	var out struct {
		Collections []collection `json:"collections"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("webflow content source list collections parse: %w", err)
	}

	return out.Collections, nil
}

func (s *Source) Get(
	ctx context.Context, kind content.DocumentKind, slug string, locale string,
) (content.DocumentQueryResult, error) {
	externalCollection, exist := s.externalCollectionLookup[kind]
	if !exist {
		return content.DocumentQueryResult{}, content.ErrInvalidDocumentKind
	}

	q := url.Values{}
	q.Set("limit", "1")
	q.Set("slug", slug)

	u := fmt.Sprintf(
		"%s/collections/%s/items/live?%s",
		s.baseURL,
		externalCollection.ID,
		q.Encode(),
	)

	s.logger.Debug("webflow source get", "url", u)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return content.DocumentQueryResult{}, fmt.Errorf("webflow content source get req: %w", err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.secretToken))

	resp, err := s.client.Do(req)
	if err != nil {
		return content.DocumentQueryResult{}, fmt.Errorf("webflow content source get resp: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return content.DocumentQueryResult{}, fmt.Errorf(
			"webflow content source get resp status not OK: %q", resp.Status,
		)
	}

	var queryResult itemQueryResult
	if err := json.NewDecoder(resp.Body).Decode(&queryResult); err != nil {
		return content.DocumentQueryResult{}, fmt.Errorf("webflow content source parse: %w", err)
	}

	if queryResult.Pagination.Total == 0 {
		return content.DocumentQueryResult{}, fmt.Errorf(
			"webflow content source query: expected 1 got %d",
			queryResult.Pagination.Total,
		)
	}

	schema := s.documentKindLookup[externalCollection.Slug]
	item := queryResult.Items[0]

	out := content.DocumentQueryResult{
		Document: content.Document{
			ID:     item.ID,
			Kind:   kind,
			Slug:   slug,
			Locale: locale,
		},
		Version: content.DocumentVersion{},
	}

	for key, value := range schema.Fields {
		externalValue, exist := item.FieldData[key]
		if value.Required && !exist {
			return content.DocumentQueryResult{}, fmt.Errorf(
				"webflow content source: required field %s not found", key,
			)
		}

		switch value.Target {
		case content.DocumentTargetInvalid:
			return content.DocumentQueryResult{}, fmt.Errorf(
				"webflow content source: invalid field %s type", key,
			)
		case content.DocumentTargetBody:
			source, ok := externalValue.(string)
			if !ok {
				return content.DocumentQueryResult{}, fmt.Errorf(
					"webflow content source html invalid source: %T",
					externalValue,
				)
			}

			nodes, err := html.Parse(source)
			if err != nil {
				return content.DocumentQueryResult{}, fmt.Errorf(
					"webflow content source html parse: %w", err,
				)
			}

			out.Version.Content.Regions = append(out.Version.Content.Regions, content.ContentRegion{
				Key:   key,
				Nodes: nodes,
			})
		case content.DocumentTargetMetadata:
			if err := out.Version.Metadata.AppendAny(key, value.MetadataValueKind, externalValue); err != nil {
				return content.DocumentQueryResult{}, fmt.Errorf(
					"webflow content source failed to parse metadata: %w",
					err,
				)
			}
		}
	}

	return out, nil
}

func (s *Source) List(
	ctx context.Context, info *content.DocumentQueryInfo,
) ([]content.DocumentQueryResult, error) {
	return nil, nil
}
