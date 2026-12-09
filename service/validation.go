package service

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/krushna-cctech/TaskFlow/model"
)

// Limits from the user stories (US-01, US-04, US-11).
const (
	maxBoardName   = 100
	maxTitle       = 200
	maxDescription = 5000
	maxQuery       = 200
	maxLimit       = 200
)

// checkBoardName trims the name and checks it is not blank or too long.
func checkBoardName(name string) (string, error) {
	name = strings.TrimSpace(name)
	var v ValidationError
	switch {
	case name == "":
		v.Add("name", "Name is required.")
	case utf8.RuneCountInString(name) > maxBoardName:
		v.Add("name", "Name must be at most 100 characters.")
	}
	return name, v.Err()
}

// checkTitle trims the title, records a problem if there is one, and returns
// the trimmed title.
func checkTitle(v *ValidationError, title string) string {
	title = strings.TrimSpace(title)
	switch {
	case title == "":
		v.Add("title", "Title is required.")
	case utf8.RuneCountInString(title) > maxTitle:
		v.Add("title", "Title must be at most 200 characters.")
	}
	return title
}

func checkDescription(v *ValidationError, description *string) {
	if description != nil && utf8.RuneCountInString(*description) > maxDescription {
		v.Add("description", "Description must be at most 5000 characters.")
	}
}

func checkPriority(v *ValidationError, priority *string) {
	if priority != nil && !validPriority(*priority) {
		v.Add("priority", "Priority must be low, medium or high.")
	}
}

func checkStatus(v *ValidationError, status string) {
	if !validStatus(status) {
		v.Add("status", "Status must be todo, in_progress or done.")
	}
}

func validPriority(p string) bool {
	return p == model.PriorityLow || p == model.PriorityMedium || p == model.PriorityHigh
}

func validStatus(s string) bool {
	return s == model.StatusTodo || s == model.StatusInProgress || s == model.StatusDone
}

// checkFilter validates the task list query and returns the offset the
// cursor points to. The cursor is simply the number of tasks to skip.
func checkFilter(f model.TaskFilter) (offset int, err error) {
	var v ValidationError
	switch f.State {
	case model.StateActive, model.StateArchived, model.StateTrashed:
	default:
		v.Add("state", "State must be active, archived or trashed.")
	}
	if f.Status != "" {
		checkStatus(&v, f.Status)
	}
	if utf8.RuneCountInString(f.Query) > maxQuery {
		v.Add("q", "Search text must be at most 200 characters.")
	}
	for _, p := range f.Priorities {
		if !validPriority(p) {
			v.Add("priority", "Priority must be low, medium or high.")
			break
		}
	}
	if f.DueFrom != nil && f.DueTo != nil && f.DueFrom.After(*f.DueTo) {
		v.Add("due_from", "due_from must be on or before due_to.")
	}
	if f.Limit < 1 || f.Limit > maxLimit {
		v.Add("limit", "Limit must be between 1 and 200.")
	}
	if f.Cursor != "" {
		n, convErr := strconv.Atoi(f.Cursor)
		if convErr != nil || n < 0 {
			v.Add("cursor", "Cursor is invalid.")
		}
		offset = n
	}
	return offset, v.Err()
}
