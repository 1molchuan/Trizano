//go:build !js

package pdf

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/1molchuan/trizano/native/client"
)

const (
	// cacheBlockSize is the 64 KiB granularity of the LRU block cache.
	cacheBlockSize = 64 << 10
	// initialHeadBytes and initialTailBytes are fetched in parallel at open
	// without a separate HEAD round trip, covering PDF header, trailer, xref
	// table, and typical linearized first-page objects in one RTT.
	initialHeadBytes = 256 << 10
	initialTailBytes = 256 << 10
	// baseFetchSize is the aligned Range fetch size on a cache miss (256 KiB),
	// amortized over high-latency links; sequential reads double up to maxFetchSize.
	baseFetchSize = 256 << 10
	maxFetchSize  = 512 << 10
	// maxCacheBytes caps cached file bytes per open PDF at 8 MiB.
	maxCacheBytes = 8 << 20
	// smallFileLimit fetches files up to 2 MiB whole into memory.
	smallFileLimit = 2 << 20
)

var contentRangeRe = regexp.MustCompile(`^bytes (\d+)-(\d+)/(\d+)$`)

type cachedBlock struct {
	idx  int64
	data []byte
}

// RangeSource serves PDF bytes over HTTP Range in cached blocks (or whole in
// memory when <= 2 MiB), minimizing round trips on high-latency links.
type RangeSource struct {
	http client.Doer
	url  string
	size int64
	etag string

	// whole holds the entire file when size <= smallFileLimit.
	whole []byte
	// tailStart and tailData hold the initial suffix Range [tailStart, size)
	// without losing unaligned leading bytes of the xref/trailer region.
	tailStart int64
	tailData  []byte

	mu             sync.Mutex
	lru            *list.List
	blocks         map[int64]*list.Element
	cachedBytes    int64
	lastFetchStart int64
	lastFetchEnd   int64
	lastFetchSize  int64

	bytesRead atomic.Int64
	requests  atomic.Int64
}

type rangeReply struct {
	start int64
	total int64
	etag  string
	data  []byte
	err   error
}

// OpenRangeSource fetches head and tail ranges in parallel (no HEAD RTT) and
// prepares on-demand reading.
func OpenRangeSource(ctx context.Context, doer client.Doer, fullURL string) (*RangeSource, error) {
	// Overlap pdf-worker process/WASM startup with the first network RTT.
	go warmWorker()

	headCh := make(chan rangeReply, 1)
	tailCh := make(chan rangeReply, 1)
	go func() {
		headCh <- doRangeGET(ctx, doer, fullURL, fmt.Sprintf("bytes=0-%d", initialHeadBytes-1))
	}()
	go func() {
		tailCh <- doRangeGET(ctx, doer, fullURL, fmt.Sprintf("bytes=-%d", initialTailBytes))
	}()

	head := <-headCh
	tail := <-tailCh
	if head.err != nil {
		return nil, head.err
	}
	if tail.err != nil {
		return nil, tail.err
	}
	if head.etag != "" && tail.etag != "" && head.etag != tail.etag {
		return nil, errors.New("文件已变更，请刷新")
	}
	total := head.total
	if total <= 0 {
		return nil, errors.New("文件为空或无法获取大小")
	}

	rs := &RangeSource{
		http:      doer,
		url:       fullURL,
		size:      total,
		etag:      head.etag,
		tailStart: total,
		lru:       list.New(),
		blocks:    map[int64]*list.Element{},
	}
	rs.requests.Add(2)
	rs.bytesRead.Add(int64(len(head.data)) + int64(len(tail.data)))

	// Small files (<= 2 MiB): stitch head + tail, fetching only any middle gap.
	if total <= smallFileLimit {
		whole := make([]byte, total)
		copy(whole[head.start:], head.data)
		copy(whole[tail.start:], tail.data)
		headEnd := head.start + int64(len(head.data))
		if headEnd < tail.start {
			mid := doRangeGET(ctx, doer, fullURL, fmt.Sprintf("bytes=%d-%d", headEnd, tail.start-1))
			if mid.err != nil {
				return nil, mid.err
			}
			if rs.etag != "" && mid.etag != "" && mid.etag != rs.etag {
				return nil, errors.New("文件已变更，请刷新")
			}
			rs.requests.Add(1)
			rs.bytesRead.Add(int64(len(mid.data)))
			copy(whole[mid.start:], mid.data)
		}
		rs.whole = whole
		return rs, nil
	}

	rs.tailStart = tail.start
	rs.tailData = tail.data
	rs.cachedBytes = int64(len(tail.data))
	rs.storeSpanLocked(head.start, head.data)
	return rs, nil
}

func doRangeGET(ctx context.Context, doer client.Doer, fullURL, rangeHeader string) rangeReply {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return rangeReply{err: err}
	}
	req.Header.Set("Range", rangeHeader)
	res, err := doer.Do(req)
	if err != nil {
		return rangeReply{err: err}
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return rangeReply{err: errors.New("文件为空")}
	}
	if res.StatusCode != http.StatusPartialContent && res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		if err := checkHTTPStatus(res.StatusCode, string(body)); err != nil {
			return rangeReply{err: err}
		}
		return rangeReply{err: fmt.Errorf("分段读取失败（HTTP %d）", res.StatusCode)}
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return rangeReply{err: err}
	}
	if res.StatusCode == http.StatusOK {
		return rangeReply{start: 0, total: int64(len(data)), etag: res.Header.Get("ETag"), data: data}
	}
	m := contentRangeRe.FindStringSubmatch(res.Header.Get("Content-Range"))
	if m == nil {
		return rangeReply{err: fmt.Errorf("无效的 Content-Range：%s", res.Header.Get("Content-Range"))}
	}
	start, _ := strconv.ParseInt(m[1], 10, 64)
	total, _ := strconv.ParseInt(m[3], 10, 64)
	return rangeReply{start: start, total: total, etag: res.Header.Get("ETag"), data: data}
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

func (r *RangeSource) Size() int64 { return r.size }

// BytesRead returns total HTTP response body bytes fetched so far.
func (r *RangeSource) BytesRead() int64 { return r.bytesRead.Load() }

// Requests returns total HTTP requests issued so far.
func (r *RangeSource) Requests() int64 { return r.requests.Load() }

func (r *RangeSource) ReadAt(ctx context.Context, offset int64, length int) ([]byte, error) {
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
		// Serve any suffix overlapping the pinned tail buffer directly.
		if pos >= r.tailStart {
			n := copy(out[filled:], r.tailData[pos-r.tailStart:])
			filled += n
			pos += int64(n)
			continue
		}
		blkIdx := pos / cacheBlockSize
		blkOff := int(pos % cacheBlockSize)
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
	start, end := r.planFetchLocked(idx)
	r.mu.Unlock()

	rep := doRangeGET(ctx, r.http, r.url, fmt.Sprintf("bytes=%d-%d", start, end-1))
	if rep.err != nil {
		return nil, rep.err
	}
	// Weak ETags cannot be sent in If-Range without forcing a 200 full download
	// from http.ServeContent; check ETag on the 206 response instead.
	if r.etag != "" && rep.etag != "" && rep.etag != r.etag {
		return nil, errors.New("文件已变更，请刷新")
	}
	r.requests.Add(1)
	r.bytesRead.Add(int64(len(rep.data)))

	r.mu.Lock()
	r.lastFetchStart = start
	r.lastFetchEnd = start + int64(len(rep.data))
	r.lastFetchSize = r.lastFetchEnd - start
	r.storeSpanLocked(rep.start, rep.data)
	el := r.blocks[idx]
	r.lru.MoveToFront(el)
	data := el.Value.(*cachedBlock).data
	r.mu.Unlock()
	return data, nil
}

// planFetchLocked picks an aligned [start, end) range for missing block idx,
// doubling the fetch size up to maxFetchSize on sequential reads and trimming
// already-cached edge blocks. Caller holds r.mu.
func (r *RangeSource) planFetchLocked(idx int64) (int64, int64) {
	pos := idx * cacheBlockSize
	var start, end int64
	switch {
	case r.lastFetchSize > 0 && pos >= r.lastFetchEnd && pos < r.lastFetchEnd+cacheBlockSize:
		size := min(maxFetchSize, max(baseFetchSize, r.lastFetchSize*2))
		start = pos
		end = start + size
	case r.lastFetchSize > 0 && pos < r.lastFetchStart && pos >= r.lastFetchStart-cacheBlockSize:
		size := min(maxFetchSize, max(baseFetchSize, r.lastFetchSize*2))
		end = r.lastFetchStart
		start = max(0, end-size)
	default:
		start = (pos / baseFetchSize) * baseFetchSize
		end = start + baseFetchSize
	}
	if end > r.size {
		end = r.size
	}
	// Stop before the already-held tail buffer (rounding up to include block idx).
	if r.tailStart < end {
		tailBlk := ((r.tailStart + cacheBlockSize - 1) / cacheBlockSize) * cacheBlockSize
		if tailBlk > pos+cacheBlockSize && tailBlk < end {
			end = tailBlk
		}
	}
	// Trim edge blocks already in the LRU cache without crossing idx.
	for start < pos {
		if _, ok := r.blocks[start/cacheBlockSize]; !ok {
			break
		}
		start += cacheBlockSize
	}
	for end > pos+cacheBlockSize {
		lastIdx := (end - 1) / cacheBlockSize
		if _, ok := r.blocks[lastIdx]; !ok {
			break
		}
		end = lastIdx * cacheBlockSize
	}
	return start, end
}

// storeSpanLocked slices an aligned span into 64 KiB cache blocks and enforces
// the 8 MiB cache budget. Caller holds r.mu.
func (r *RangeSource) storeSpanLocked(start int64, data []byte) {
	for off := int64(0); off < int64(len(data)); {
		abs := start + off
		blkIdx := abs / cacheBlockSize
		end := min(int64(len(data)), off+cacheBlockSize)
		chunk := data[off:end]
		if el, ok := r.blocks[blkIdx]; ok {
			r.lru.MoveToFront(el)
		} else {
			el := r.lru.PushFront(&cachedBlock{idx: blkIdx, data: chunk})
			r.blocks[blkIdx] = el
			r.cachedBytes += int64(len(chunk))
		}
		off = end
	}
	for r.cachedBytes > maxCacheBytes && r.lru.Len() > 1 {
		old := r.lru.Back()
		b := old.Value.(*cachedBlock)
		r.lru.Remove(old)
		delete(r.blocks, b.idx)
		r.cachedBytes -= int64(len(b.data))
	}
}
