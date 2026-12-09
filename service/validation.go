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

// checkConfirmName checks the name typed in the delete-board dialog.
func checkConfirmName(name string) error {
	var v ValidationError
	switch {
	case name == "":
		v.Add("confirm_name", "confirm_name is required.")
	case utf8.RuneCountInString(name) > maxBoardName:
		v.Add("confirm_name", "confirm_name must be at most 100 characters.")
	}
	return v.Err()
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

func validPriority(p string) bool {
	return p == model.PriorityLow || p == model.PriorityMedium || p == model.PriorityHigh
}

// checkFilter validates the task list query and returns the offset the
// cursor points to. The cursor is simply the number of tasks to skip.
func checkFilter(f model.TaskFilter, columns []model.Column) (offset int, err error) {
	var v ValidationError
	switch f.State {
	case model.StateActive, model.StateArchived, model.StateTrashed:
	default:
		v.Add("state", "State must be active, archived or trashed.")
	}
	if utf8.RuneCountInString(f.Query) > maxQuery {
		v.Add("q", "Search text must be at most 200 characters.")
	}
	if f.ColumnID != 0 && findColumn(columns, f.ColumnID) == nil {
		v.Add("column_id", "Column does not belong to this board.")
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
