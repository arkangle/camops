package visca

import (
	"bytes"
	"errors"
	"testing"
)

func TestIPRoundTrip(t *testing.T) {
	payload := []byte{0x81, 0x01, 0x04, 0x00, 0x02, 0xFF}
	pkt := EncodeIP(PayloadCommand, 0x01020304, payload)
	want := []byte{0x01, 0x00, 0x00, 0x06, 0x01, 0x02, 0x03, 0x04}
	if !bytes.Equal(pkt[:8], want) {
		t.Fatalf("header % X, want % X", pkt[:8], want)
	}
	pt, seq, got, err := DecodeIP(pkt)
	if err != nil || pt != PayloadCommand || seq != 0x01020304 || !bytes.Equal(got, payload) {
		t.Fatalf("decode: %v %v % X %v", pt, seq, got, err)
	}
	if _, _, _, err := DecodeIP(pkt[:5]); err == nil {
		t.Error("expected short packet error")
	}
	if _, _, _, err := DecodeIP(pkt[:10]); err == nil {
		t.Error("expected length mismatch error")
	}
}

func TestClassify(t *testing.T) {
	if k, _ := classify([]byte{0x90, 0x41, 0xFF}); k != replyAck {
		t.Error("ack")
	}
	if k, _ := classify([]byte{0x90, 0x51, 0xFF}); k != replyCompletion {
		t.Error("completion")
	}
	if k, _ := classify([]byte{0x90, 0x50, 0x02, 0xFF}); k != replyCompletion {
		t.Error("inquiry completion")
	}
	k, e := classify([]byte{0x90, 0x62, 0x41, 0xFF})
	if k != replyError || e.Code != ErrCodeNotExecutable || e.Socket != 2 {
		t.Errorf("error: %v %+v", k, e)
	}
	var verr *Error
	if !errors.As(error(e), &verr) {
		t.Error("errors.As")
	}
	if k, _ := classify([]byte{0x81, 0x01, 0xFF}); k != replyOther {
		t.Error("other")
	}
}

func TestSplitMessages(t *testing.T) {
	got := splitMessages([]byte{0x90, 0x41, 0xFF, 0x90, 0x51, 0xFF, 0x90})
	if len(got) != 2 || !bytes.Equal(got[1], []byte{0x90, 0x51, 0xFF}) {
		t.Fatalf("got %X", got)
	}
}
