// Package atem speaks the Blackmagic ATEM switcher control protocol (UDP port
// 9910) far enough to follow and switch program and preview: the subset camops
// needs for an ATEM Mini.
//
// Blackmagic does not publish this protocol. The layout here follows the
// community documentation used by open-source clients (atem-connection,
// PyATEMMax, libqatemcontrol). Parsing is tolerant: unknown commands are
// skipped and only the leading fields of each known command are read, since
// command lengths grow between firmware versions.
//
// # Packets
//
// Every UDP datagram starts with a 12-byte header:
//
//	0-1   flags (top 5 bits) | packet length incl. header (low 11 bits)
//	2-3   session id
//	4-5   ack id: the peer's packet id being acknowledged (FlagAck)
//	6-9   unused here
//	10-11 packet id of this packet (FlagReliable), 15 bits, wrapping
//
// The payload is a run of commands, each:
//
//	0-1   command length incl. this 8-byte header
//	2-3   unused
//	4-7   four-character name, e.g. "PrgI"
//	8-    data
package atem

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// DefaultPort is the switcher's UDP control port.
const DefaultPort = 9910

// Header flags.
const (
	FlagReliable      = 0x01 // the receiver must acknowledge this packet
	FlagHello         = 0x02 // session setup
	FlagResend        = 0x04 // this is a retransmission
	FlagRequestResend = 0x08
	FlagAck           = 0x10 // AckID acknowledges one of the peer's packets
)

const (
	headerLen    = 12
	cmdHeaderLen = 8
	maxPacketLen = 0x7ff // 11-bit length field
	idMask       = 0x7fff
)

// Hello payload first bytes.
const (
	helloConnect  = 0x01 // client → switcher: open a session
	helloAccepted = 0x02 // switcher → client: session accepted
	helloFull     = 0x03 // switcher → client: no free client slots
)

// Packet is one decoded datagram.
type Packet struct {
	Flags    uint8
	Session  uint16
	AckID    uint16
	PacketID uint16
	Payload  []byte
}

// Encode returns the datagram bytes.
func (p Packet) Encode() []byte {
	b := make([]byte, headerLen+len(p.Payload))
	binary.BigEndian.PutUint16(b[0:], uint16(p.Flags)<<11|uint16(len(b))&maxPacketLen)
	binary.BigEndian.PutUint16(b[2:], p.Session)
	binary.BigEndian.PutUint16(b[4:], p.AckID)
	binary.BigEndian.PutUint16(b[10:], p.PacketID)
	copy(b[headerLen:], p.Payload)
	return b
}

// DecodePacket parses a datagram.
func DecodePacket(b []byte) (Packet, error) {
	if len(b) < headerLen {
		return Packet{}, fmt.Errorf("atem: short packet (%d bytes)", len(b))
	}
	word := binary.BigEndian.Uint16(b[0:])
	n := int(word & maxPacketLen)
	if n < headerLen || n > len(b) {
		return Packet{}, fmt.Errorf("atem: bad packet length %d (datagram %d bytes)", n, len(b))
	}
	return Packet{
		Flags:    uint8(word >> 11),
		Session:  binary.BigEndian.Uint16(b[2:]),
		AckID:    binary.BigEndian.Uint16(b[4:]),
		PacketID: binary.BigEndian.Uint16(b[10:]),
		Payload:  b[headerLen:n],
	}, nil
}

// helloPacket is the client's session request. The bytes match what
// Blackmagic's own software sends; session 0x53ab is arbitrary.
func helloPacket() []byte {
	return []byte{0x10, 0x14, 0x53, 0xab, 0, 0, 0, 0, 0, 0x3a, 0, 0, helloConnect, 0, 0, 0, 0, 0, 0, 0}
}

// Command is one command inside a payload.
type Command struct {
	Name string // four characters
	Data []byte
}

// EncodeCommands packs commands into a payload.
func EncodeCommands(cmds ...Command) []byte {
	var out []byte
	for _, c := range cmds {
		h := make([]byte, cmdHeaderLen)
		binary.BigEndian.PutUint16(h[0:], uint16(cmdHeaderLen+len(c.Data)))
		copy(h[4:8], c.Name)
		out = append(out, h...)
		out = append(out, c.Data...)
	}
	return out
}

// DecodeCommands splits a payload into commands.
func DecodeCommands(b []byte) ([]Command, error) {
	var out []Command
	for len(b) > 0 {
		if len(b) < cmdHeaderLen {
			return out, errors.New("atem: truncated command header")
		}
		n := int(binary.BigEndian.Uint16(b[0:]))
		if n < cmdHeaderLen || n > len(b) {
			return out, fmt.Errorf("atem: bad command length %d", n)
		}
		out = append(out, Command{Name: string(b[4:8]), Data: b[cmdHeaderLen:n]})
		b = b[n:]
	}
	return out, nil
}

// ---- commands camops sends (mix effect 0 throughout) ----

func meSource(name string, source int) Command {
	d := make([]byte, 4)
	binary.BigEndian.PutUint16(d[2:], uint16(source))
	return Command{Name: name, Data: d}
}

// CmdSetPreview selects the preview input.
func CmdSetPreview(source int) Command { return meSource("CPvI", source) }

// CmdSetProgram puts an input on program directly, without a transition.
func CmdSetProgram(source int) Command { return meSource("CPgI", source) }

// CmdCut swaps program and preview at once.
func CmdCut() Command { return Command{Name: "DCut", Data: make([]byte, 4)} }

// CmdAuto runs the selected transition (mix by default) from preview to program.
func CmdAuto() Command { return Command{Name: "DAut", Data: make([]byte, 4)} }

// Mix transition rate limits, in frames.
const (
	MinMixRate = 1
	MaxMixRate = 250
)

// CmdSetMixRate sets how many frames the mix transition (Auto) takes.
func CmdSetMixRate(frames int) Command {
	return Command{Name: "CTMx", Data: []byte{0, byte(frames), 0, 0}}
}

// ---- commands the switcher sends ----

// Input is one switcher source.
type Input struct {
	Number    int    `json:"number"`
	Name      string `json:"name"`
	ShortName string `json:"short_name"`
}

// Well-known source numbers.
const (
	SourceBlack = 0
	SourceBars  = 1000
)

func cstring(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		b = b[:i]
	}
	return strings.TrimSpace(string(b))
}

func putString(dst []byte, s string) { copy(dst, s) }

// videoModeRates maps the switcher's video mode (VidM) to frames per second,
// the unit transition rates count in. Interlaced modes count frames, not
// fields. Modes not listed give 0 (unknown).
var videoModeRates = map[byte]float64{
	0: 29.97, 1: 25, 2: 29.97, 3: 25, // 525i59.94 / 625i50 (4:3 and 16:9)
	4: 50, 5: 59.94, // 720p
	6: 25, 7: 29.97, // 1080i50, 1080i59.94
	8: 23.976, 9: 24, 10: 25, 11: 29.97, 12: 50, 13: 59.94, // 1080p
	14: 23.976, 15: 24, 16: 25, 17: 29.97, 18: 50, 19: 59.94, // 2160p
}

// VideoMode1080p25 is the VidM mode for 1080p25.
const VideoMode1080p25 = 10

// apply updates st from one switcher command. It returns false for commands
// it does not follow (or cannot read).
func (st *State) apply(c Command) bool {
	d := c.Data
	switch c.Name {
	case "_pin": // product name
		st.Product = cstring(d)
	case "InPr": // input properties: index u16, long name [20], short name [4], …
		if len(d) < 26 {
			return false
		}
		in := Input{Number: int(binary.BigEndian.Uint16(d[0:])), Name: cstring(d[2:22]), ShortName: cstring(d[22:26])}
		for i := range st.Inputs {
			if st.Inputs[i].Number == in.Number {
				st.Inputs[i] = in
				return true
			}
		}
		st.Inputs = append(st.Inputs, in)
	case "PrgI": // program input: me u8, pad, source u16
		if len(d) < 4 || d[0] != 0 {
			return false
		}
		st.Program = int(binary.BigEndian.Uint16(d[2:]))
	case "PrvI": // preview input: me u8, pad, source u16, …
		if len(d) < 4 || d[0] != 0 {
			return false
		}
		st.Preview = int(binary.BigEndian.Uint16(d[2:]))
	case "TrPs": // transition position: me u8, in transition u8, frames left u8, pad, position u16 (0-10000)
		if len(d) < 6 || d[0] != 0 {
			return false
		}
		st.InTransition = d[1] != 0
		st.Position = int(binary.BigEndian.Uint16(d[4:]))
	case "TMxP": // mix transition parameters: me u8, rate u8 (frames)
		if len(d) < 2 || d[0] != 0 {
			return false
		}
		st.MixRate = int(d[1])
	case "VidM": // video mode: mode u8, …
		if len(d) < 1 {
			return false
		}
		st.FrameRate = videoModeRates[d[0]]
	case "InCm": // initial state complete
		st.initialized = true
	default:
		return false
	}
	return true
}

// ---- encoders for the emulator (and tests) ----

func cmdProduct(name string) Command {
	d := make([]byte, 44)
	putString(d, name)
	return Command{Name: "_pin", Data: d}
}

func cmdVersion() Command { return Command{Name: "_ver", Data: []byte{0, 2, 0, 30}} }

func cmdInput(in Input) Command {
	d := make([]byte, 36)
	binary.BigEndian.PutUint16(d[0:], uint16(in.Number))
	putString(d[2:22], in.Name)
	putString(d[22:26], in.ShortName)
	return Command{Name: "InPr", Data: d}
}

func cmdProgram(source int) Command { return meSource("PrgI", source) }

func cmdPreview(source int) Command {
	c := meSource("PrvI", source)
	c.Data = append(c.Data, 0, 0, 0, 0)
	return c
}

func cmdTransition(in bool, framesLeft, position int) Command {
	d := make([]byte, 8)
	if in {
		d[1] = 1
	}
	d[2] = byte(framesLeft)
	binary.BigEndian.PutUint16(d[4:], uint16(position))
	return Command{Name: "TrPs", Data: d}
}

func cmdMixRate(frames int) Command {
	return Command{Name: "TMxP", Data: []byte{0, byte(frames), 0, 0}}
}

func cmdVideoMode(mode byte) Command { return Command{Name: "VidM", Data: []byte{mode, 0, 0, 0}} }

func cmdInitComplete() Command { return Command{Name: "InCm", Data: make([]byte, 4)} }

// newer reports whether packet id a comes after b (15-bit wrapping ids).
func newer(a, b uint16) bool {
	d := (a - b) & idMask
	return d != 0 && d < 0x4000
}
