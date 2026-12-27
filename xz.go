package main

/*
#cgo linux LDFLAGS: -llzma
#cgo windows LDFLAGS: -Wl,-Bstatic -llzma -Wl,-Bdynamic

#define LZMA_API_STATIC
#include <stdint.h>
#include <stdlib.h>
#include <lzma.h>

typedef struct {
	lzma_stream strm;
} xzStream;

static xzStream *xzStreamNew(void) {
	xzStream *s = (xzStream *)calloc(1, sizeof(xzStream));
	if (s == NULL) {
		return NULL;
	}
	lzma_stream strm = LZMA_STREAM_INIT;
	s->strm = strm;
	if (lzma_stream_decoder(&s->strm, UINT64_MAX, LZMA_CONCATENATED) != LZMA_OK) {
		free(s);
		return NULL;
	}
	return s;
}

static void xzStreamFree(xzStream *s) {
	if (s == NULL) {
		return;
	}
	lzma_end(&s->strm);
	free(s);
}

static int xzStreamDecode(xzStream *s, const uint8_t *in, size_t inLen, size_t *inUsed,
	uint8_t *out, size_t outLen, size_t *outUsed, int finish) {
	s->strm.next_in = in;
	s->strm.avail_in = inLen;
	s->strm.next_out = out;
	s->strm.avail_out = outLen;
	lzma_ret ret = lzma_code(&s->strm, finish ? LZMA_FINISH : LZMA_RUN);
	*inUsed = inLen - s->strm.avail_in;
	*outUsed = outLen - s->strm.avail_out;
	// Clear the Go pointers before returning to Go.
	s->strm.next_in = NULL;
	s->strm.avail_in = 0;
	s->strm.next_out = NULL;
	s->strm.avail_out = 0;
	return (int)ret;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"io"
	"unsafe"
)

const (
	xzOK        = 0
	xzStreamEnd = 1
)

type xzReader struct {
	stream    *C.xzStream
	src       io.Reader
	inBuf     []byte
	outBuf    []byte
	inOff     int
	inLen     int
	outOff    int
	outLen    int
	srcEOF    bool
	streamEnd bool
}

func newXZReader(src io.Reader) (*xzReader, error) {
	stream := C.xzStreamNew()
	if stream == nil {
		return nil, errors.New("failed to initialize xz decoder")
	}

	return &xzReader{
		stream: stream,
		src:    src,
		inBuf:  make([]byte, 256*1024),
		outBuf: make([]byte, 1024*1024),
	}, nil
}

func (r *xzReader) Close() error {
	if r.stream != nil {
		C.xzStreamFree(r.stream)
		r.stream = nil
	}
	return nil
}

func xzError(ret int) error {
	switch ret {
	case 5:
		return errors.New("xz: memory allocation failed")
	case 6:
		return errors.New("xz: memory limit reached")
	case 7:
		return errors.New("xz: format error")
	case 8:
		return errors.New("xz: options error")
	case 9:
		return errors.New("xz: data error")
	case 10:
		return io.ErrUnexpectedEOF
	case 11:
		return errors.New("xz: program error")
	default:
		return fmt.Errorf("xz: decoder error %d", ret)
	}
}

func (r *xzReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	if r.outOff < r.outLen {
		n := copy(p, r.outBuf[r.outOff:r.outLen])
		r.outOff += n
		return n, nil
	}
	if r.streamEnd {
		return 0, io.EOF
	}

	for {
		if r.inOff == r.inLen && !r.srcEOF {
			n, err := r.src.Read(r.inBuf)
			r.inOff = 0
			r.inLen = n
			if err == io.EOF {
				r.srcEOF = true
			} else if err != nil {
				return 0, err
			}
		}

		var inPtr *C.uint8_t
		if r.inLen > r.inOff {
			inPtr = (*C.uint8_t)(unsafe.Pointer(&r.inBuf[r.inOff]))
		}

		// Decode into p when p is large. Decode into outBuf for small reads.
		direct := len(p) >= len(r.outBuf)
		var outPtr *C.uint8_t
		var outCap int
		if direct {
			outPtr = (*C.uint8_t)(unsafe.Pointer(&p[0]))
			outCap = len(p)
		} else {
			outPtr = (*C.uint8_t)(unsafe.Pointer(&r.outBuf[0]))
			outCap = len(r.outBuf)
		}

		var inUsed, outUsed C.size_t
		finish := C.int(0)
		if r.srcEOF {
			finish = 1
		}
		ret := int(C.xzStreamDecode(
			r.stream,
			inPtr, C.size_t(r.inLen-r.inOff), &inUsed,
			outPtr, C.size_t(outCap), &outUsed,
			finish,
		))
		r.inOff += int(inUsed)

		if outUsed > 0 {
			if ret == xzStreamEnd {
				r.streamEnd = true
			} else if ret != xzOK {
				return 0, xzError(ret)
			}

			if direct {
				return int(outUsed), nil
			}
			r.outOff = 0
			r.outLen = int(outUsed)
			n := copy(p, r.outBuf[:r.outLen])
			r.outOff = n
			return n, nil
		}

		switch ret {
		case xzOK:
			if r.srcEOF && inUsed == 0 && outUsed == 0 {
				return 0, io.ErrUnexpectedEOF
			}
		case xzStreamEnd:
			r.streamEnd = true
			return 0, io.EOF
		default:
			return 0, xzError(ret)
		}
	}
}
