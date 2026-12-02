// Package protocol2 implements the Dobot Protocol 2 frame and its Linux
// serial transport.
package protocol2

import (
	"bytes"
	"fmt"
)

const (
	syncByte   = 0xaa
	maxParams  = 253
	minPayload = 2
	maxFrame   = maxParams + minPayload + 4
)

var syncWord = []byte{syncByte, syncByte}

// Packet is an unescaped Protocol 2 payload.
type Packet struct {
	ID      byte
	Control byte
	Params  []byte
}

// Encode returns a complete frame whose checksum covers ID, Control, and Params.
func Encode(packet Packet) ([]byte, error) {
	if len(packet.Params) > maxParams {
		return nil, fmt.Errorf("protocol 2: %d parameter bytes exceeds %d", len(packet.Params), maxParams)
	}

	frame := make([]byte, len(packet.Params)+minPayload+4)
	frame[0], frame[1] = syncByte, syncByte
	frame[2] = byte(len(packet.Params) + minPayload)
	frame[3], frame[4] = packet.ID, packet.Control
	copy(frame[5:], packet.Params)
	frame[len(frame)-1] = -sum(frame[3 : len(frame)-1])
	return frame, nil
}

func sum(data []byte) byte {
	var sum byte
	for _, b := range data {
		sum += b
	}
	return sum
}

type decoder struct {
	data []byte
}

func (d *decoder) next() (Packet, bool) {
	for {
		header := bytes.Index(d.data, syncWord)
		if header < 0 {
			// A header may straddle separate reads.
			if len(d.data) > 0 && d.data[len(d.data)-1] == syncByte {
				d.data = append(d.data[:0], syncByte)
			} else {
				d.data = d.data[:0]
			}
			return Packet{}, false
		}
		d.data = d.data[header:]
		if len(d.data) < 3 {
			return Packet{}, false
		}
		length := int(d.data[2])
		if length < minPayload {
			d.data = d.data[1:]
			continue
		}
		size := length + 4
		if len(d.data) < size {
			return Packet{}, false
		}
		if sum(d.data[3:size]) != 0 {
			d.data = d.data[1:]
			continue
		}

		packet := Packet{
			ID:      d.data[3],
			Control: d.data[4],
			Params:  bytes.Clone(d.data[5 : size-1]),
		}
		d.data = d.data[size:]
		return packet, true
	}
}
