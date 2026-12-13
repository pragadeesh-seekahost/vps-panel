package pipe

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"
)

var (
	errRead  = errors.New("reading failed")
	errWrite = errors.New("disk full")
)

func TestRunCopiesEverything(t *testing.T) {
	var got bytes.Buffer
	err := Run(func(w io.Writer) error {
		_, err := w.Write(bytes.Repeat([]byte("x"), 1<<20))
		return err
	}, func(r io.Reader) error {
		_, err := io.Copy(&got, r)
		return err
	})
	if err != nil || got.Len() != 1<<20 {
		t.Fatal(got.Len(), err)
	}
}

func TestRunReportsTheProducerWhenItFailsFirst(t *testing.T) {
	err := Run(func(w io.Writer) error {
		w.Write([]byte("part"))
		return errRead
	}, func(r io.Reader) error {
		if _, err := io.ReadAll(r); err != nil {
			return errors.New("unexpected end of data")
		}
		return nil
	})
	if !errors.Is(err, errRead) {
		t.Fatal(err)
	}
}

func TestRunReportsTheConsumerWhenItFailsFirst(t *testing.T) {
	stopped := make(chan error, 1)
	err := Run(func(w io.Writer) error {
		for {
			if _, err := w.Write(make([]byte, 4096)); err != nil {
				stopped <- err
				return errors.New("broken pipe")
			}
		}
	}, func(r io.Reader) error {
		io.ReadFull(r, make([]byte, 10000))
		return errWrite
	})
	if !errors.Is(err, errWrite) {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the producer was left blocked")
	}
}

func TestRunAcceptsAConsumerThatStopsEarly(t *testing.T) {
	err := Run(func(w io.Writer) error {
		for i := 0; i < 100; i++ {
			if _, err := w.Write(make([]byte, 4096)); err != nil {
				return err
			}
		}
		return nil
	}, func(r io.Reader) error {
		_, err := io.ReadFull(r, make([]byte, 4096))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRunReportsAProducerFailingAfterTheConsumerStopped(t *testing.T) {
	err := Run(func(w io.Writer) error {
		for i := 0; i < 100; i++ {
			if _, err := w.Write(make([]byte, 4096)); err != nil {
				return err
			}
		}
		return errRead
	}, func(r io.Reader) error {
		_, err := io.ReadFull(r, make([]byte, 4096))
		return err
	})
	if !errors.Is(err, errRead) {
		t.Fatal(err)
	}
}
