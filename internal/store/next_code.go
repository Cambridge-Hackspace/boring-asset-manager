package store

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/generators"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/models"
)

// trailingNumber splits a code into what comes before its last run of
// digits, and the digits.
var trailingNumber = regexp.MustCompile(`^(.*?)([0-9]+)$`)

// NextCode suggests the code to give the next asset of a generator type:
// one more than the highest code of that type ending in a number, keeping
// its prefix and zero-padding (after HS-105, HS-106; after BIN-0099,
// BIN-0100), and not taken. It is empty when no code of the type ends in a
// number.
func (s *Store) NextCode(generatorType string) (string, error) {
	return s.nextCode(generatorType, nil)
}

// NextCodeLike suggests the next code of a generator type in the series of
// code: one more than the highest code with its prefix, as NextCode does,
// so that after SP-014 comes SP-015 however high the HS- codes go. It is
// empty when code does not end in a number.
func (s *Store) NextCodeLike(generatorType, code string) (string, error) {
	m := trailingNumber.FindStringSubmatch(code)
	if m == nil {
		return "", nil
	}
	return s.nextCode(generatorType, &m[1])
}

// nextCode is NextCode among the codes with prefix, or all when it is nil.
func (s *Store) nextCode(generatorType string, only *string) (string, error) {
	return nextCodeIn(storeQuerier{s}, generatorType, only)
}

// nextCodeIn is nextCode, reading the codes through q, such as a
// transaction's.
func nextCodeIn(q vendorQuerier, generatorType string, only *string) (string, error) {
	if !generators.HasSeries(generatorType) {
		return "", nil
	}
	rows, err := q.Query("SELECT assigned_code FROM asset_generator_keys WHERE generator_type = ?", generatorType)
	if err != nil {
		return "", fmt.Errorf("reading codes: %w", err)
	}
	defer rows.Close()
	taken := map[string]bool{}
	var prefix, digits string
	var highest uint64
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return "", fmt.Errorf("scanning code: %w", err)
		}
		taken[code] = true
		m := trailingNumber.FindStringSubmatch(code)
		if m == nil || (only != nil && m[1] != *only) {
			continue
		}
		n, err := strconv.ParseUint(m[2], 10, 64)
		if err != nil {
			continue
		}
		if digits == "" || n > highest {
			prefix, digits, highest = m[1], m[2], n
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if digits == "" {
		return "", nil
	}
	for n := highest + 1; ; n++ {
		code := fmt.Sprintf("%s%0*d", prefix, len(digits), n)
		if !taken[code] {
			return code, nil
		}
	}
}

// ErrNextCode is a next code that cannot be asked for: of a type that does
// not run in series, or like a code that is no code of that type or does
// not end in a number.
var ErrNextCode = errors.New("no next code")

// CheckNextCode says why the next code of a series cannot be asked for, if
// it cannot: its type must run in series, and what it is like must be a
// code of that type, ending in a number to count on from. It gives the
// example as it is kept.
func CheckNextCode(n models.NextCode) (models.NextCode, error) {
	like, err := generators.CheckSeries(n.GeneratorType, n.Like)
	if err != nil {
		return n, fmt.Errorf("%w: %v", ErrNextCode, err)
	}
	n.Like = like
	return n, nil
}

// PeekNextCode is the code an asset created now would be given for n: the
// next of its series, or what it is like when the series has not begun.
// It takes nothing: two who peek see the same code, and only creating an
// asset takes one.
func (s *Store) PeekNextCode(n models.NextCode) (string, error) {
	n, err := CheckNextCode(n)
	if err != nil {
		return "", err
	}
	return nextOfSeries(storeQuerier{s}, n)
}

// nextOfSeries is the next code of n's series, read through q, or what n
// is like when no code of its type has that prefix yet. n is checked.
func nextOfSeries(q vendorQuerier, n models.NextCode) (string, error) {
	m := trailingNumber.FindStringSubmatch(n.Like)
	next, err := nextCodeIn(q, n.GeneratorType, &m[1])
	if err != nil {
		return "", err
	}
	if next == "" {
		// The series starts here. Nothing has its prefix, so what it is
		// like is not taken either.
		return n.Like, nil
	}
	if err := generators.ValidateGeneratorCode(n.GeneratorType, next); err != nil {
		return "", fmt.Errorf("%w: the series like %q has run out: %q is not a %s code: %v", ErrNextCode, n.Like, next, n.GeneratorType, err)
	}
	return next, nil
}
