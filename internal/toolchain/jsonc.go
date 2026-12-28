package toolchain

import "bytes"

// jsonc gives JSON with comments, trailing commas and a byte order mark, the form of angular.json, as plain JSON.
// Anything else that is not JSON stays and fails to decode.
func jsonc(src []byte) []byte {
	const quote, slash, star, comma, escape, line, cr = byte(34), byte('/'), byte('*'), byte(','), byte(92), byte(10), byte(13)
	src = bytes.TrimPrefix(src, []byte{0xef, 0xbb, 0xbf})
	out := make([]byte, 0, len(src))
	pending := -1 // the index in out of a comma that may be a trailing one
	for i := 0; i < len(src); i++ {
		c := src[i]
		next := byte(0)
		if i+1 < len(src) {
			next = src[i+1]
		}
		switch {
		case c == quote:
			pending = -1
			j := i + 1
			for ; j < len(src) && src[j] != quote; j++ {
				if src[j] == escape {
					j++
				}
			}
			j = min(j+1, len(src))
			out = append(out, src[i:j]...)
			i = j - 1
		case c == slash && next == slash:
			for i+1 < len(src) && src[i+1] != line && src[i+1] != cr {
				i++
			}
			out = append(out, ' ')
		case c == slash && next == star:
			end := bytes.Index(src[i+2:], []byte{star, slash})
			if end < 0 {
				return append(out, src[i:]...)
			}
			i += end + 3
			out = append(out, ' ')
		case c == ']' || c == '}':
			if pending >= 0 {
				out[pending] = ' '
				pending = -1
			}
			out = append(out, c)
		default:
			if c == comma {
				pending = len(out)
			} else if c != ' ' && c != line && c != byte(9) && c != cr {
				pending = -1
			}
			out = append(out, c)
		}
	}
	return out
}
