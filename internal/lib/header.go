package lib

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// FormatVersion is the current on-image scheme version. It is written into
// every image's header and checked on reveal, so a future change to the
// layout, KDF, or cipher can be detected instead of silently producing
// garbage.
const FormatVersion uint8 = 1

// HeaderSize is the fixed serialized size, in bytes, of a Header. It is
// stored in the clear at a seed-independent location alongside the salt, and
// reserved in the capacity math.
const HeaderSize = headerMagicSize + 1 /*version*/ + 1 /*kdf id*/ +
	4 /*time*/ + 4 /*memory*/ + 1 /*threads*/ + 1 /*keylen*/

const headerMagicSize = 4

// headerMagic marks an image as produced by this tool. An observer can see
// it (it's at a fixed spot), which is acceptable: the README already notes
// the fixed salt slot reveals the tool was used; only where the secret lives
// stays hidden.
var headerMagic = [headerMagicSize]byte{'H', 'D', 'N', '1'}

// ErrUnknownFormat is returned when an image lacks this tool's header magic —
// it wasn't produced by this tool, or was produced by an incompatible build.
var ErrUnknownFormat = errors.New("not a hidden image, or unknown format")

// ErrUnsupportedVersion is returned when an image's header version is one this
// build doesn't understand.
var ErrUnsupportedVersion = errors.New("unsupported hidden format version")

// Header is the versioned metadata stored in the clear in every image. It
// records the format version and the exact KDF parameters used, so reveal can
// reproduce the keys even after the defaults change.
type Header struct {
	Version uint8
	KDF     KDFID
	Params  KDFParams
}

// DefaultHeader returns a header for the current format version and default
// KDF parameters — what hide writes.
func DefaultHeader() Header {
	return Header{
		Version: FormatVersion,
		KDF:     KDFArgon2id,
		Params:  DefaultKDFParams(),
	}
}

// MarshalBinary serializes the header to exactly HeaderSize bytes.
func (h Header) MarshalBinary() ([]byte, error) {
	buf := make([]byte, HeaderSize)
	n := copy(buf, headerMagic[:])
	buf[n] = h.Version
	buf[n+1] = byte(h.KDF)
	binary.BigEndian.PutUint32(buf[n+2:], h.Params.Time)
	binary.BigEndian.PutUint32(buf[n+6:], h.Params.Memory)
	buf[n+10] = h.Params.Threads
	if h.Params.KeyLen > 255 {
		return nil, fmt.Errorf("key length %d does not fit in header", h.Params.KeyLen)
	}
	buf[n+11] = byte(h.Params.KeyLen)
	return buf, nil
}

// AssociatedData returns the additional authenticated data that binds an
// image's cleartext header and salt to its ciphertext. Passing it to Encrypt
// and Decrypt means any tampering with the stored format version or KDF params
// (or the salt) makes decryption fail authentication rather than silently
// derive a wrong key. hide and reveal must build it identically, which is why
// it lives here rather than being assembled at each call site.
func AssociatedData(hdr Header, salt []byte) ([]byte, error) {
	headerBytes, err := hdr.MarshalBinary()
	if err != nil {
		return nil, err
	}
	aad := make([]byte, 0, len(headerBytes)+len(salt))
	aad = append(aad, headerBytes...)
	aad = append(aad, salt...)
	return aad, nil
}

// ParseHeader deserializes a header from the first HeaderSize bytes of data,
// validating the magic and version. A wrong magic yields ErrUnknownFormat and
// an unknown version yields ErrUnsupportedVersion, so callers can tell "not
// ours" apart from "ours but too new".
func ParseHeader(data []byte) (Header, error) {
	if len(data) < HeaderSize {
		return Header{}, ErrUnknownFormat
	}
	if [headerMagicSize]byte(data[:headerMagicSize]) != headerMagic {
		return Header{}, ErrUnknownFormat
	}
	n := headerMagicSize
	h := Header{
		Version: data[n],
		KDF:     KDFID(data[n+1]),
		Params: KDFParams{
			Time:    binary.BigEndian.Uint32(data[n+2:]),
			Memory:  binary.BigEndian.Uint32(data[n+6:]),
			Threads: data[n+10],
			KeyLen:  uint32(data[n+11]),
		},
	}
	if h.Version != FormatVersion {
		return Header{}, fmt.Errorf("%w: %d", ErrUnsupportedVersion, h.Version)
	}
	if h.KDF != KDFArgon2id {
		return Header{}, fmt.Errorf("%w: kdf %d", ErrUnsupportedVersion, h.KDF)
	}
	return h, nil
}
