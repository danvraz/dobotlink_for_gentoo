package protocol2

import (
	"bytes"
	"testing"
)

func TestEncodeGetPose(t *testing.T) {
	got, err := Encode(Packet{ID: 10})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0xaa, 0xaa, 0x02, 0x0a, 0x00, 0xf6}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x, want % x", got, want)
	}
	if _, err := Encode(Packet{Params: make([]byte, maxParams+1)}); err == nil {
		t.Fatal("encoded parameters outside the length field")
	}
}

func TestDecoderSplitHeaderAndChecksum(t *testing.T) {
	var decoder decoder
	decoder.data = []byte{0x32, 0xaa}
	if _, ok := decoder.next(); ok {
		t.Fatal("read a frame before its header arrived")
	}
	decoder.data = append(decoder.data,
		0xaa, 0x02, 0x0a, 0x00, 0xf7, // Incorrect checksum.
		0xaa, 0xaa, 0x00, // Incorrect length.
		0xaa, 0xaa, 0x05, 0x02, 0x00, 0x01, 0x02, 0x03, 0xf8,
		0xaa, 0xaa, 0x02, 0x0a, 0x00, 0xf6,
	)
	packet, ok := decoder.next()
	if !ok || packet.ID != 2 || !bytes.Equal(packet.Params, []byte{1, 2, 3}) {
		t.Fatalf("first reply = %#v, %t", packet, ok)
	}
	packet, ok = decoder.next()
	if !ok || packet.ID != 10 || len(packet.Params) != 0 {
		t.Fatalf("second reply = %#v, %t", packet, ok)
	}
}
