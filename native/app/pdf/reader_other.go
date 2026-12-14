//go:build !js

package pdf

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/1molchuan/trizano/native/client"
)

const (
	// blockSize is the aligned HTTP Range fetch unit (64 KiB, docs-report §1.1).
	blockSize = 64 << 10
	// maxCacheBytes caps the per-document block cache at 8 MiB (128 blocks).
	maxCacheBytes = 8 << 20
	// smallFileLimit fetches files up to 2 MiB in a single GET to avoid extra RTTs.
	smallFileLimit = 2 << 20
)

// BytesSource serves an in-memory PDF slice as a ReadSource.
type BytesSource struct {
	data []byte
}

// NewBytesSource wraps data as a ReadSource.
func NewBytesSource(data []byte) *BytesSource { return &BytesSource{data: data} }

func (b *BytesSource) Size() int64 { return int64(len(b.data)) }

func (b *BytesSource) ReadAt(_ context.Context, offset int64, length int) ([]byte, error) {
	if offset < 0 || length < 0 {
		return nil, fmt.Errorf("无效的读取范围：%d+%d", offset, length)
	}
	if offset >= int64(len(b.data)) || length == 0 {
		return nil, nil
	}
	end := min(offset+int64(length), int64(len(b.data)))
	return b.data[offset:end], nil
}

type cachedBlock struct {
	idx  int64
	data []byte
}

// RangeSource reads a PDF on demand through client.Doer using 64 KiB aligned
// HTTP Range requests backed by an 8 MiB LRU cache. Files up to 2 MiB are
// fetched whole in a single GET.
type RangeSource struct {
	http client.Doer
	url  string
	size int64
	etag string

	// whole holds the entire file when size <= smallFileLimit.
	whole []byte

	mu          sync.Mutex
	lru         *list.List
	blocks      map[int64]*list.Element
	cachedBytes int64

	bytesRead atomic.Int64
	requests  atomic.Int64
}

// OpenRangeSource probes fullURL with HEAD and returns a RangeSource ready to
// serve PDFium's reads. For files <= 2 MiB it fetches the whole file up front.
func OpenRangeSource(ctx context.Context, doer client.Doer, fullURL string) (*RangeSource, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, fullURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-store")
	res, err := doer.Do(req)
	if err != nil {
		return nil, err
	}
	res.Body.Close()
	if err := checkHTTPStatus(res.StatusCode, ""); err != nil {
		return nil, err
	}
	size, err := strconv.ParseInt(res.Header.Get("Content-Length"), 10, 64)
	if err != nil || size <= 0 {
		return nil, errors.New("文件为空或无法获取大小")
	}
	rs := &RangeSource{
		http:   doer,
		url:    fullURL,
		size:   size,
		etag:   res.Header.Get("ETag"),
		lru:    list.New(),
		blocks: map[int64]*list.Element{},
	}
	if size <= smallFileLimit {
		data, err := rs.fetchWhole(ctx)
		if err != nil {
			return nil, err
		}
		rs.whole = data
		rs.size = int64(len(data))
	}
	return rs, nil
}

func checkHTTPStatus(code int, body string) error {
	switch {
	case code >= 200 && code <= 299:
		return nil
	case code == http.StatusNotFound:
		return errors.New("文件不存在或已被删除")
	case code == http.StatusForbidden:
		if msg := strings.TrimSpace(body); msg != "" {
			return errors.New(msg)
		}
		return errors.New("没有权限访问此文件")
	default:
		return fmt.Errorf("加载失败（HTTP %d）", code)
	}
}

func (r *RangeSource) fetchWhole(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-store")
	res, err := r.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if err := checkHTTPStatus(res.StatusCode, string(body)); err != nil {
		return nil, err
	}
	r.requests.Add(1)
	r.bytesRead.Add(int64(len(body)))
	return body, nil
}

func (r *RangeSource) Size() int64 { return r.size }

// BytesRead returns total HTTP response body bytes fetched so far.
func (r *RangeSource) BytesRead() int64 { return r.bytesRead.Load() }

// Requests returns total HTTP GET requests issued so far.
func (r *RangeSource) Requests() int64 { return r.requests.Load() }

func (r *RangeSource) ReadAt(ctx context.Context, offset int64, length int) ([]byte, error) {
	if offset < 0 || length < 0 {
		return nil, fmt.Errorf("无效的读取范围：%d+%d", offset, length)
	}
	if offset >= r.size || length == 0 {
		return nil, nil
	}
	if offset+int64(length) > r.size {
		length = int(r.size - offset)
	}
	if r.whole != nil {
		return r.whole[offset : offset+int64(length)], nil
	}
	out := make([]byte, length)
	filled := 0
	pos := offset
	for filled < length {
		blkIdx := pos / blockSize
		blkOff := int(pos % blockSize)
		blk, err := r.getBlock(ctx, blkIdx)
		if err != nil {
			return nil, err
		}
		if blkOff >= len(blk) {
			return out[:filled], nil
		}
		n := copy(out[filled:], blk[blkOff:])
		filled += n
		pos += int64(n)
	}
	return out, nil
}

func (r *RangeSource) getBlock(ctx context.Context, idx int64) ([]byte, error) {
	r.mu.Lock()
	if el, ok := r.blocks[idx]; ok {
		r.lru.MoveToFront(el)
		data := el.Value.(*cachedBlock).data
		r.mu.Unlock()
		return data, nil
	}
	r.mu.Unlock()

	start := idx * blockSize
	end := min(start+blockSize-1, r.size-1)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	req.Header.Set("Cache-Control", "no-store")
	res, err := r.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusPartialContent {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		if err := checkHTTPStatus(res.StatusCode, string(body)); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("分段读取失败（HTTP %d）", res.StatusCode)
	}
	// Weak ETags cannot be sent in If-Range without forcing a 200 full download
	// from http.ServeContent; check ETag on the 206 response instead.
	if r.etag != "" {
		if got := res.Header.Get("ETag"); got != "" && got != r.etag {
			return nil, errors.New("文件已变更，请刷新")
		}
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	r.requests.Add(1)
	r.bytesRead.Add(int64(len(data)))

	r.mu.Lock()
	if el, ok := r.blocks[idx]; ok {
		r.lru.MoveToFront(el)
		r.mu.Unlock()
		return el.Value.(*cachedBlock).data, nil
	}
	el := r.lru.PushFront(&cachedBlock{idx: idx, data: data})
	r.blocks[idx] = el
	r.cachedBytes += int64(len(data))
	for r.cachedBytes > maxCacheBytes && r.lru.Len() > 1 {
		old := r.lru.Back()
		b := old.Value.(*cachedBlock)
		r.lru.Remove(old)
		delete(r.blocks, b.idx)
		r.cachedBytes -= int64(len(b.data))
	}
	r.mu.Unlock()
	return data, nil
}
