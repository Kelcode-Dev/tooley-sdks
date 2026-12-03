package tooley

import (
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"
	"os"
	"strings"
)

// Multipart spools to a private file rather than buffering unbounded input in
// memory. The caller owns its readers; a reader blocked in Read cannot be
// interrupted by the context unless it independently supports cancellation.
type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.reader.Read(p)
}
func removeFile(name string) { _ = os.Remove(name) }
func encodeMultipart(ctx context.Context, params []byte, uploads []Upload) (*os.File, int64, string, error) {
	for _, u := range uploads {
		if u.Data == nil || u.Filename == "" || strings.ContainsAny(u.Filename, "\r\n\x00") {
			return nil, 0, "", failure("invalid upload")
		}
		for _, r := range u.Filename {
			if r < 32 || r == 127 {
				return nil, 0, "", failure("invalid upload filename")
			}
		}
		if u.ContentType != "" {
			if _, _, e := mime.ParseMediaType(u.ContentType); e != nil || strings.ContainsAny(u.ContentType, "\r\n\x00") {
				return nil, 0, "", failure("invalid upload content type")
			}
		}
	}
	f, e := os.CreateTemp("", "tooley-upload-*")
	if e != nil {
		return nil, 0, "", failure("temporary storage")
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			removeFile(f.Name())
		}
	}()
	w := multipart.NewWriter(f)
	if e = w.WriteField("params", string(params)); e != nil {
		return nil, 0, "", failure("temporary storage")
	}
	for _, u := range uploads {
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "files", "filename": u.Filename}))
		ct := u.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		h.Set("Content-Type", ct)
		part, e := w.CreatePart(h)
		if e != nil {
			return nil, 0, "", failure("multipart encoding")
		}
		if _, e = io.Copy(part, contextReader{ctx, u.Data}); e != nil {
			if ctx.Err() != nil {
				return nil, 0, "", transportError(ctx, e)
			}
			return nil, 0, "", failure("upload read or temporary storage")
		}
	}
	if e = w.Close(); e != nil {
		return nil, 0, "", failure("multipart encoding")
	}
	n, e := f.Seek(0, io.SeekCurrent)
	if e != nil {
		return nil, 0, "", failure("temporary storage")
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return nil, 0, "", failure("temporary storage")
	}
	ok = true
	return f, n, w.FormDataContentType(), nil
}
