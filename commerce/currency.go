package commerce

import (
	"database/sql/driver"
	"errors"
	"fmt"
)

type Currency uint32

const (
	CurrencyInvalid Currency = iota
	CurrencyEUR
	CurrencyUSD
	Currency_MAX
)

var ErrInvalidCurrency = errors.New("invalid currency")

var currencyStringLookup = [Currency_MAX]string{
	CurrencyInvalid: "invalid",
	CurrencyEUR:     "eur",
	CurrencyUSD:     "usd",
}

func (c Currency) String() string {
	if c == CurrencyInvalid || c >= Currency_MAX {
		c = CurrencyInvalid
	}

	return currencyStringLookup[c]
}

func (c Currency) MarshalText() ([]byte, error) {
	if c == CurrencyInvalid || c >= Currency_MAX {
		return nil, ErrInvalidCurrency
	}

	return []byte(c.String()), nil
}

func (c *Currency) UnmarshalText(text []byte) error {
	v := string(text)
	var out Currency
	for currency, l := range currencyStringLookup {
		if v == l {
			out = Currency(currency)
			break
		}
	}

	if out == CurrencyInvalid || out >= Currency_MAX {
		return fmt.Errorf("%w: %s", ErrInvalidCurrency, v)
	}

	*c = out
	return nil
}

func (c *Currency) Scan(src any) error {
	switch v := src.(type) {
	case string:
		return c.UnmarshalText([]byte(v))
	case []byte:
		return c.UnmarshalText(v)
	default:
		return fmt.Errorf("%w: cannot scan %T", ErrInvalidCurrency, src)
		// FIXME(nico): probably good to handle the integer types here too
	}
}

func (c Currency) Value() (driver.Value, error) {
	b, err := c.MarshalText()
	return string(b), err
}
