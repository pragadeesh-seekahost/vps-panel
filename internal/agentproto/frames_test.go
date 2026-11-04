package agentproto

import (
	"bytes"
	"crypto/rand"
	"io"
	"testing"
)

func TestFramesRoundTrip(t *testing.T) {
	data := make([]byte, 3*MaxFrame+17)
	_, _ = rand.Read(data)
	var buf bytes.Buffer
	fw := NewFrameWriter(&buf)
	if _, err := fw.Write(data[:100]); err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data[100:]); err != nil {
		t.Fatal(err)
	}
	if err := fw.Close(); err != nil {
		t.Fatal(err)
	}
	buf.WriteString(`{"ok":true}`) // what follows the stream stays readable
	fr := NewFrameReader(&buf)
	got, err := io.ReadAll(fr)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) || !fr.Done() {
		t.Fatal("payload differs")
	}
	if rest := buf.String(); rest != `{"ok":true}` {
		t.Fatalf("trailer consumed: %q", rest)
	}
}

func TestFramesTruncated(t *testing.T) {
	var buf bytes.Buffer
	fw := NewFrameWriter(&buf)
	_, _ = fw.Write([]byte("hello world"))
	b := buf.Bytes()[:8] // header + part of the payload, no end frame
	if _, err := io.ReadAll(NewFrameReader(bytes.NewReader(b))); err == nil {
		t.Fatal("truncated stream read as complete")
	}
	var empty bytes.Buffer
	_ = NewFrameWriter(&empty).Close()
	got, err := io.ReadAll(NewFrameReader(&empty))
	if err != nil || len(got) != 0 {
		t.Fatalf("empty stream: %q %v", got, err)
	}
	huge := []byte{0xff, 0xff, 0xff, 0xff}
	if _, err := io.ReadAll(NewFrameReader(bytes.NewReader(huge))); err == nil {
		t.Fatal("oversized frame accepted")
	}
}
