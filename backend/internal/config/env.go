package config

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
)

// env reads variables and collects what is wrong with them. Problems never
// include a variable's value, because someone may have put a secret there. Those
// of the catalog do name its entries.
type env struct {
	values   map[string]string // the FOYER_* variables
	known    map[string]bool   // the names the app has asked for
	problems []error
}

func newEnv(environ []string) *env {
	e := &env{values: make(map[string]string), known: make(map[string]bool)}
	for _, variable := range environ {
		if name, value, ok := strings.Cut(variable, "="); ok && strings.HasPrefix(name, "FOYER_") {
			e.values[name] = strings.TrimSpace(value)
		}
	}
	return e
}

// get returns a variable's value. One set to nothing counts as unset.
func (e *env) get(name string) string {
	e.known[name] = true
	return e.values[name]
}

func (e *env) anySet(names ...string) bool {
	set := false
	for _, name := range names {
		set = e.get(name) != "" || set
	}
	return set
}

func (e *env) refuse(name, problem string) {
	e.problems = append(e.problems, errors.New(name+": "+problem))
}

func (e *env) err() error {
	return errors.Join(e.problems...)
}

// finish refuses the variables the app never asked for, then returns every
// problem.
func (e *env) finish() error {
	for _, name := range slices.Sorted(maps.Keys(e.values)) {
		if !e.known[name] {
			e.refuse(name, "unknown variable")
		}
	}
	return e.err()
}

// required parses a variable that must be set. On a problem it returns the
// zero value.
func required[T any](e *env, name string, parse func(string) (T, error)) T {
	value := e.get(name)
	if value == "" {
		e.refuse(name, "is required")
		var zero T
		return zero
	}
	return parsed(e, name, value, parse)
}

// optional parses fallback when the variable is unset, or returns the zero
// value when fallback is empty.
func optional[T any](e *env, name, fallback string, parse func(string) (T, error)) T {
	value := e.get(name)
	if value == "" {
		value = fallback
	}
	if value == "" {
		var zero T
		return zero
	}
	return parsed(e, name, value, parse)
}

func parsed[T any](e *env, name, value string, parse func(string) (T, error)) T {
	result, err := parse(value)
	if err == nil {
		return result
	}
	// Without the path, which is the secret itself if someone set the variable
	// to that.
	if pathError, ok := errors.AsType[*fs.PathError](err); ok {
		err = errors.New("can't read the file: " + pathError.Err.Error())
	}
	problems := []error{err}
	if joined, ok := err.(interface{ Unwrap() []error }); ok { //nolint:errorlint // Only a joined error itself is split.
		problems = joined.Unwrap()
	}
	for _, problem := range problems {
		e.refuse(name, problem.Error())
	}
	var zero T
	return zero
}

// fromFile makes a parser of a secret file's path from a parser of its content.
func fromFile[T any](parse func(string) (T, error)) func(string) (T, error) {
	return func(path string) (T, error) {
		content, err := os.ReadFile(path) //nolint:gosec // The deployer chooses the path.
		if err != nil {
			var zero T
			return zero, err
		}
		return parse(string(content))
	}
}
