package routing

import "errors"

type failedCandidateError struct {
	candidate Model
	err       error
}

func (e *failedCandidateError) Error() string {
	if e.err == nil {
		return "candidate failed"
	}
	return e.err.Error()
}

func (e *failedCandidateError) Unwrap() error {
	return e.err
}

func wrapFailedCandidate(candidate Model, err error) error {
	if err == nil {
		return nil
	}
	return &failedCandidateError{candidate: candidate, err: err}
}

func metricCandidateFromError(err error, fallback Model) Model {
	var failed *failedCandidateError
	if errors.As(err, &failed) && failed.candidate != nil {
		return failed.candidate
	}
	return fallback
}
