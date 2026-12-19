package domain

import "rivet/src/shared/failures"

func errEmptyField(field string) error {
	return failures.New(failures.KindInvalidInput, field+" must not be empty")
}

func errInvalidField(message string) error {
	return failures.New(failures.KindInvalidInput, message)
}
