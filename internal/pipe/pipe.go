// Package pipe streams one side's output into another and reports the failure that caused the stop.
package pipe

import (
	"errors"
	"io"
)

var errStopped = errors.New("the receiving side stopped")

// Run streams produce's output into consume. When one side fails, the other usually fails too only
// because its partner stopped, so the side that ended first decides the error. A consumer that
// succeeds early still waits for the producer, whose failure means the data was not whole.
func Run(produce func(io.Writer) error, consume func(io.Reader) error) error {
	pr, pw := io.Pipe()
	produced := make(chan error, 1)
	go func() {
		err := produce(pw)
		produced <- err
		pw.CloseWithError(err)
	}()
	cerr := consume(pr)
	select {
	case perr := <-produced:
		if perr != nil {
			return perr
		}
		return cerr
	default:
	}
	if cerr != nil {
		pr.CloseWithError(errStopped)
		<-produced
		return cerr
	}
	_, _ = io.Copy(io.Discard, pr)
	return <-produced
}
