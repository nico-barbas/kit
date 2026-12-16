package types

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
)

type Option[T any] struct {
	value T
	some  bool
}

func Some[T any](v T) Option[T] {
	return Option[T]{value: v, some: true}
}

func None[T any]() Option[T] {
	return Option[T]{}
}

func (o Option[T]) Get() (T, bool) {
	return o.value, o.some
}

func (o Option[T]) GetOr(fallback T) T {
	if !o.some {
		return fallback
	}
	return o.value
}

func (o Option[T]) IsSome() bool {
	return o.some
}

func (o Option[T]) MarshalJSON() ([]byte, error) {
	if !o.some {
		return []byte("null"), nil
	}
	return json.Marshal(o.value)
}

func (o *Option[T]) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*o = None[T]()
		return nil
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*o = Some(value)
	return nil
}

func (o *Option[T]) Scan(src any) error {
	var n sql.Null[T]
	if err := n.Scan(src); err != nil {
		return err
	}

	o.value, o.some = n.V, n.Valid
	return nil
}

func (o Option[T]) Value() (driver.Value, error) {
	if !o.some {
		return nil, nil
	}

	return sql.Null[T]{V: o.value, Valid: true}.Value()
}
