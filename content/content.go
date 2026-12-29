package content

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/nico-barbas/kit/core"
	"github.com/nico-barbas/kit/types"
)

var (
	PluginManifest = core.PluginManifest{
		Name:         "content",
		Version:      "0.0.1-a",
		Dependencies: []string{},
	}
)

// For these types since it needs to be as generic as possible and
// interface with external systems, IDs will have to be strings
type (
	Document struct {
		ID                 string               `db:"id" json:"id"`
		PublishedVersionID types.Option[string] `db:"published_version_id" json:"published_version_id"`
		Kind               DocumentKind         `db:"kind" json:"kind"`
		Slug               string               `db:"slug" json:"slug"`
		Locale             string               `db:"locale" json:"locale"`
	}

	DocumentKind       string
	DocumentKindLookup map[string]DocumentSchema

	DocumentVersion struct {
		ID         string    `db:"id" json:"id"`
		DocumentID string    `db:"document_id" json:"document_id"`
		Content    Content   `db:"content" json:"content"`
		CreatedAt  time.Time `db:"created_at" json:"created_at"`

		Metadata Metadata `db:"-" json:"metadata"`
	}
)

//---------------------Metadata implementation----------------------//

type (
	// NOTE(nico): We could has a heuristic. If field count push past that heuristic,
	// we sort it to the Metadata by keys on scan. That would allow to binary search
	// when looking for keys in memory
	Metadata struct {
		flags  MetadataFlag    `db:"-" json:"-"`
		Fields []MetadataField `db:"-" json:"fields"`
	}

	MetadataFlag uint

	MetadataField struct {
		MetadataValue
		VersionID string `db:"version_id" json:"version_id"`
		Key       string `db:"key" json:"key"`
	}

	// NOTE(nico): ValueNumber cover both the int and floating points
	// Precision should be completely fine for this use case
	MetadataValue struct {
		Kind        MetadataValueKind `db:"kind" json:"kind"`
		ValueText   string            `db:"value_text" json:"value_text"`
		ValueNumber float64           `db:"value_number" json:"value_number"`
		ValueBool   bool              `db:"value_bool" json:"value_bool"`
		ValueTime   time.Time         `db:"value_time" json:"value_time"`
		ValueRef    string            `db:"value_ref" json:"value_ref"`
	}

	MetadataValueKind int
)

const (
	MetadataFlagSorted MetadataFlag = 1 << iota
)

// NOTE(nico): I would kill for the ability to codegen this
// directly in go
const (
	MetadataValueKindInvalid MetadataValueKind = iota
	MetadataValueKindText
	MetadataValueKindNumber
	MetadataValueKindBool
	MetadataValueKindTime
	MetadataValueKindRef
	MetadataValueKind_MAX
)

var errInvalidMetadataValueKind = errors.New("invalid metadata value kind")
var errInvalidMetadataValue = errors.New("invalid metadata value type")

var metadataValueKindStringLookup = [MetadataValueKind_MAX]string{
	MetadataValueKindInvalid: "invalid",
	MetadataValueKindText:    "text",
	MetadataValueKindNumber:  "number",
	MetadataValueKindBool:    "bool",
	MetadataValueKindTime:    "time",
	MetadataValueKindRef:     "ref",
}

func (k MetadataValueKind) String() string {
	if k >= MetadataValueKind_MAX {
		k = MetadataValueKindInvalid
	}

	return metadataValueKindStringLookup[k]
}

func (k MetadataValueKind) MarshalText() ([]byte, error) {
	if k == MetadataValueKindInvalid || k >= MetadataValueKind_MAX {
		return nil, errInvalidMetadataValueKind
	}

	return []byte(k.String()), nil
}

func (k *MetadataValueKind) UnmarshalText(text []byte) error {
	v := string(text)

	var out MetadataValueKind
	for kind, l := range metadataValueKindStringLookup {
		if v == l {
			out = MetadataValueKind(kind)
		}
	}

	if out == MetadataValueKindInvalid || out >= MetadataValueKind_MAX {
		return errInvalidMetadataValueKind
	}

	*k = out
	return nil
}

func ParseMetadataValue(kind MetadataValueKind, value any) (MetadataValue, error) {
	var out MetadataValue
	out.Kind = kind

	switch kind {
	case MetadataValueKindInvalid:
		return MetadataValue{}, errInvalidMetadataValueKind
	case MetadataValueKindText:
		v, ok := value.(string)
		if !ok {
			return MetadataValue{}, fmt.Errorf("%w %T", errInvalidMetadataValue, value)
		}
		out.ValueText = v
	case MetadataValueKindNumber:
		switch v := value.(type) {
		case string:
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return MetadataValue{}, err
			}

			out.ValueNumber = f
		case int32:
			out.ValueNumber = float64(v)
		case int64:
			out.ValueNumber = float64(v)
		case int:
			out.ValueNumber = float64(v)
		case uint32:
			out.ValueNumber = float64(v)
		case uint64:
			out.ValueNumber = float64(v)
		case uint:
			out.ValueNumber = float64(v)
		case float32:
			out.ValueNumber = float64(v)
		case float64:
			out.ValueNumber = v
		default:
			return MetadataValue{}, fmt.Errorf("%w %T", errInvalidMetadataValue, value)
		}
	case MetadataValueKindBool:
		switch v := value.(type) {
		case string:
			b, err := strconv.ParseBool(v)
			if err != nil {
				return MetadataValue{}, err
			}

			out.ValueBool = b
		case bool:
			out.ValueBool = v
		default:
			return MetadataValue{}, fmt.Errorf("%w %T", errInvalidMetadataValue, value)
		}
	case MetadataValueKindTime:
		switch v := value.(type) {
		case string:
			t, err := time.Parse(v, time.UnixDate)
			if err != nil {
				return MetadataValue{}, err
			}
			out.ValueTime = t
		case time.Time:
			out.ValueTime = v
		}
	case MetadataValueKindRef:
		v, ok := value.(string)
		if !ok {
			return MetadataValue{}, fmt.Errorf("%w %T", errInvalidMetadataValue, value)
		}
		out.ValueRef = v
	}

	return out, nil
}

func (m *Metadata) AppendAny(key string, kind MetadataValueKind, value any) error {
	v, err := ParseMetadataValue(kind, value)
	if err != nil {
		return err
	}

	m.Fields = append(m.Fields, MetadataField{
		MetadataValue: v,
		Key:           key,
	})
	return nil
}

func (m *Metadata) Append(key string, value MetadataValue) {
	m.Fields = append(m.Fields, MetadataField{
		MetadataValue: value,
		Key:           key,
	})
}

//-----------------------Content implementation------------------------//

type (
	// Neutral AST
	Content struct {
		Regions []ContentRegion `json:"regions"`
	}

	ContentRegion struct {
		Key   string        `json:"key"`
		Nodes []ContentNode `json:"nodes"`
	}

	ContentNode struct {
		Kind     ContentNodeKind `json:"kind"`
		Flags    ContentFlags    `json:"flags"`
		Text     string          `json:"text"`
		Level    int             `json:"level"`
		Children []ContentNode   `json:"children"`
	}

	ContentFlags uint32

	ContentNodeKind int
)

const (
	ContentFlagList ContentFlags = 1 << iota
	ContentFlagHeading
	ContentFlagURL
	ContentFlagStrong
	ContentFlagItalic
)

const ContentFlagsNone ContentFlags = 0

const (
	ContentNodeKindInvalid ContentNodeKind = iota
	ContentNodeKindBlockContainer
	ContentNodeKindBlockLeaf
	ContentNodeKindInlineSpan
	ContentNodeKindInlineText
	ContentNodeKind_MAX
)

var errInvalidContentNodeKind = errors.New("invalid content node kind")

var contentNodeKindStringLookup = [ContentNodeKind_MAX]string{
	ContentNodeKindInvalid:        "invalid",
	ContentNodeKindBlockContainer: "block_container",
	ContentNodeKindBlockLeaf:      "block_leaf",
	ContentNodeKindInlineSpan:     "inline_span",
	ContentNodeKindInlineText:     "inline_text",
}

func (k ContentNodeKind) String() string {
	if k >= ContentNodeKind_MAX {
		k = ContentNodeKindInvalid
	}

	return contentNodeKindStringLookup[k]
}

func (k ContentNodeKind) MarshalText() ([]byte, error) {
	if k == ContentNodeKindInvalid || k >= ContentNodeKind_MAX {
		return nil, errInvalidContentNodeKind
	}

	return []byte(k.String()), nil
}

func (k *ContentNodeKind) UnmarshalText(text []byte) error {
	v := string(text)

	var out ContentNodeKind
	for kind, l := range contentNodeKindStringLookup {
		if v == l {
			out = ContentNodeKind(kind)
		}
	}

	if out == ContentNodeKindInvalid || out >= ContentNodeKind_MAX {
		return errInvalidContentNodeKind
	}

	*k = out
	return nil
}

func (n *ContentNode) MergeFlags(flags ContentFlags) {
	n.Flags |= flags
}

func (b Content) Value() (driver.Value, error) {
	return json.Marshal(b)
}

func (b *Content) Scan(src any) error {
	switch v := src.(type) {
	case []byte:
		return json.Unmarshal(v, b)
	case string:
		return json.Unmarshal([]byte(v), b)
	case nil:
		*b = Content{}
		return nil
	}

	return fmt.Errorf("content: cannot scan %T into Body", src)
}

//------------------------------Schema------------------------------//

type (
	DocumentSchema struct {
		Kind   DocumentKind
		Fields DocumentSchemaFields
	}

	DocumentSchemaFields map[string]DocumentSchemaField

	DocumentSchemaField struct {
		Target            DocumentTarget
		MetadataValueKind MetadataValueKind
		Required          bool
	}

	DocumentTarget int
)

const (
	DocumentTargetInvalid DocumentTarget = iota
	DocumentTargetBody
	DocumentTargetMetadata
)

func (s *DocumentSchema) Validate() error {
	var hasBody bool

	for key, field := range s.Fields {
		switch field.Target {
		case DocumentTargetInvalid:
			return fmt.Errorf("document schema invalid field: %s", key)
		case DocumentTargetBody:
			if hasBody {
				return fmt.Errorf("documents schema duplicate body field: %s", key)
			}

			hasBody = true
		}
	}

	// Should warn or returned a predefined error
	if !hasBody {
	}

	return nil
}
