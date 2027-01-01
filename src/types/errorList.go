package types

import (
	"slices"
	"sync"
	"time"
)

// ActiveError is a problem the operator has to fix, shown on the dashboard until it is cleared.
type ActiveError struct {
	Title   string `json:"title"`
	Message string `json:"message"`
	AgeMs   int64  `json:"age_ms"`

	since time.Time
}

// ErrorList holds at most one error per title. The zero value is ready to use.
type ErrorList struct {
	mtx    sync.Mutex
	errors []ActiveError
}

// Set replaces an earlier error with the same title.
func (l *ErrorList) Set(title string, err error) {
	l.mtx.Lock()
	defer l.mtx.Unlock()
	l.remove(title)
	l.errors = append(l.errors, ActiveError{Title: title, Message: err.Error(), since: time.Now()})
}

func (l *ErrorList) Clear(title string) {
	l.mtx.Lock()
	defer l.mtx.Unlock()
	l.remove(title)
}

func (l *ErrorList) remove(title string) {
	l.errors = slices.DeleteFunc(l.errors, func(e ActiveError) bool { return e.Title == title })
}

func (l *ErrorList) Active() []ActiveError {
	l.mtx.Lock()
	defer l.mtx.Unlock()
	active := slices.Clone(l.errors)
	for i := range active {
		active[i].AgeMs = time.Since(active[i].since).Milliseconds()
	}
	return active
}
