//go:build linux

package spend

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// Line and stream bounds. A record longer than MaxLineBytes is drained to its
// newline and counted as skipped; a .zst stream stops after MaxDecodedBytes.
var (
	MaxLineBytes    = 16 << 20
	MaxDecodedBytes = int64(8) << 30
	zstdMaxWindow   = uint64(64) << 20
)

var errDecodedLimit = errors.New("decoded size limit reached")

// lineSink receives each newline-complete record (without its newline) and its
// 0-based line index; the slice is only valid during the call.
type lineSink func(index int, line []byte)

// readResult says where a read stopped: Offset is the byte after the last
// newline (the next read starts there), Lines the complete lines seen so far.
type readResult struct {
	Offset    int64
	Lines     int
	Oversized int
}

// readLines streams path from offset (line numbering continues at firstLine)
// and calls sink per complete line. Bytes after the last newline are left for
// the next read. A .zst file is always read whole.
func readLines(path string, zst bool, offset int64, firstLine int, sink lineSink) (readResult, error) {
	res := readResult{Offset: offset, Lines: firstLine}
	f, err := os.Open(path)
	if err != nil {
		return res, err
	}
	defer f.Close()
	var src io.Reader = f
	if zst {
		dec, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true),
			zstd.WithDecoderMaxWindow(zstdMaxWindow))
		if err != nil {
			return res, err
		}
		defer dec.Close()
		src = &limitedReader{r: dec, left: MaxDecodedBytes}
		res.Offset, offset = 0, 0
	} else if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return res, err
		}
	}
	br := bufio.NewReaderSize(src, 64<<10)
	var buf []byte
	oversized := false
	pos := offset
	for {
		frag, err := br.ReadSlice('\n')
		pos += int64(len(frag))
		complete := err == nil
		if !oversized {
			if len(buf)+len(frag) > MaxLineBytes {
				oversized, buf = true, buf[:0]
			} else {
				buf = append(buf, frag...)
			}
		}
		if complete {
			if oversized {
				res.Oversized++
			} else {
				sink(res.Lines, bytes.TrimSuffix(buf[:len(buf)-1], []byte("\r")))
			}
			res.Lines++
			res.Offset = pos
			buf, oversized = buf[:0], false
			continue
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			return res, nil
		}
		return res, err
	}
}

type limitedReader struct {
	r    io.Reader
	left int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.left <= 0 {
		return 0, errDecodedLimit
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	return n, err
}

func isZst(path string) bool { return strings.HasSuffix(path, ".zst") }
