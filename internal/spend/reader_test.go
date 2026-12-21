//go:build linux

package spend

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestOversizedCorruptAndPartialLinesNeverStopTheRead(t *testing.T) {
	defer func(n int) { MaxLineBytes = n }(MaxLineBytes)
	MaxLineBytes = 1024
	f := newFx(t)
	path := filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl")
	huge := assistant("s1", "big", "r", 1, opus, f.repo(), [4]int64{0, 0, 0, 999}, obj{"pad": strings.Repeat("y", 4000)})
	f.write(path,
		assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 0, 10}, nil),
		huge,
		`{"type":"assistant","message":{"usage":{"output_tokens":5`,
		assistant("s1", "m2", "r2", 2, opus, f.repo(), [4]int64{0, 0, 0, 20}, nil))
	tail := assistant("s1", "m3", "r3", 3, opus, f.repo(), [4]int64{0, 0, 0, 40}, nil)
	f.appendRaw(path, tail[:len(tail)/2])
	svc := f.service()
	snap := svc.Refresh()
	if got := total(snap, Claude); got != 30 {
		t.Fatalf("total = %d, want 30 (both valid rows, nothing from the partial tail)", got)
	}
	if snap.Coverage.SkippedLines != 2 {
		t.Fatalf("skipped = %d, want the oversized and the corrupt line", snap.Coverage.SkippedLines)
	}
	f.appendRaw(path, tail[len(tail)/2:]+"\n")
	snap = svc.Refresh()
	if got := total(snap, Claude); got != 70 {
		t.Fatalf("total after the tail completed = %d, want 70", got)
	}
	parity(t, snap, f.cold())
}

func TestReadLinesHandlesCRLFAndZstd(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "a.jsonl")
	if err := os.WriteFile(plain, []byte("one\r\ntwo\nthr"), 0o600); err != nil {
		t.Fatal(err)
	}
	var got []string
	res, err := readLines(plain, false, 0, 0, 0, func(_ int, l []byte) { got = append(got, string(l)) })
	if err != nil || strings.Join(got, ",") != "one,two" || res.Offset != 9 || res.Lines != 2 {
		t.Fatalf("plain read = %v %+v %v", got, res, err)
	}
	var buf bytes.Buffer
	w, _ := zstd.NewWriter(&buf)
	_, _ = w.Write([]byte("alpha\nbeta\n"))
	_ = w.Close()
	zst := filepath.Join(dir, "b.jsonl.zst")
	if err := os.WriteFile(zst, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	got = nil
	if _, err := readLines(zst, true, 0, 0, 0, func(_ int, l []byte) { got = append(got, string(l)) }); err != nil || strings.Join(got, ",") != "alpha,beta" {
		t.Fatalf("zstd read = %v %v", got, err)
	}
	defer func(n int64) { MaxDecodedBytes = n }(MaxDecodedBytes)
	MaxDecodedBytes = 4
	if _, err := readLines(zst, true, 0, 0, 0, func(int, []byte) {}); err == nil {
		t.Fatal("a stream past MaxDecodedBytes must stop with an error")
	}
}

func TestGrownFileIsReadOnAndARewrittenHeadIsReadAgain(t *testing.T) {
	f := newFx(t)
	path := f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"),
		assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 0, 1}, nil))
	src := &source{root: &root{name: "claude:live", provider: Claude, layout: "claude"}, path: path, group: "claude:s1"}
	first, err := readFacts(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	off := first.offset
	f.appendRaw(path, assistant("s1", "m2", "r2", 1, opus, f.repo(), [4]int64{0, 0, 0, 2}, nil)+"\n")
	grown, err := readFacts(src, first)
	if err != nil || grown != first || grown.lines != 2 || len(grown.claude.order) != 2 || grown.offset <= off {
		t.Fatalf("append not read on: %+v %v", grown, err)
	}
	data, _ := os.ReadFile(path)
	data[2] = 'X'
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f.appendRaw(path, "\n")
	again, err := readFacts(src, grown)
	if err != nil || again == grown || again.lines != 3 {
		t.Fatalf("a changed head must be read again from the start: %+v %v", again, err)
	}
}
