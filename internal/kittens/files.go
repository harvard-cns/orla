package kittens

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"

	sb "github.com/alibaba/OpenSandbox/sdks/sandbox/go"
	"github.com/go-chi/chi/v5"
)

func (s *server) file(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filename := q.Get("path")
	if filename == "" {
		http.Error(w, "missing path", http.StatusBadRequest)
		return
	}
	if !path.IsAbs(filename) {
		filename = path.Join("/", q.Get("workingDir"), filename)
	}
	ctx := r.Context()
	id, err := s.sandboxID(ctx, chi.URLParam(r, "name"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	kitten, err := sb.ConnectSandbox(ctx, s.config, id)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if r.Method == http.MethodGet {
		download, err := kitten.DownloadFileResponse(ctx, filename, r.Header.Get("Range"))
		if err != nil {
			fileError(w, err)
			return
		}
		defer func() { _ = download.Body.Close() }()
		w.Header().Set("Content-Type", "application/octet-stream")
		if download.ContentLength >= 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(download.ContentLength, 10))
		}
		if download.ContentRange != nil {
			w.Header().Set("Content-Range", download.ContentRange.Raw)
		}
		w.WriteHeader(download.StatusCode)
		_, _ = io.Copy(w, download.Body)
		return
	}
	mode := uint64(0644)
	if q.Has("mode") {
		mode, err = strconv.ParseUint(q.Get("mode"), 8, 9)
		if err != nil || mode == 0 {
			http.Error(w, "unsupported file mode", http.StatusBadRequest)
			return
		}
	}
	if q.Get("mkdir") != "true" && q.Get("mkdirParents") != "true" {
		if _, err := kitten.GetFileInfo(ctx, path.Dir(filename)); err != nil {
			fileError(w, err)
			return
		}
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<20))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			http.Error(w, "file exceeds 16 MiB", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "could not read upload", http.StatusBadRequest)
		return
	}
	// execd parses the decimal digits of this JSON number as octal.
	workerMode, _ := strconv.Atoi(strconv.FormatUint(mode, 8))
	err = kitten.UploadFile(ctx, bytes.NewReader(data), sb.UploadFileOptions{
		FileName: path.Base(filename),
		Metadata: sb.FileMetadata{Path: filename, Mode: workerMode},
	})
	if err != nil {
		fileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": filename, "size": len(data), "mode": fmt.Sprintf("%o", mode)})
}

func fileError(w http.ResponseWriter, err error) {
	var apiErr *sb.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode >= 400 && apiErr.StatusCode < 500 {
		http.Error(w, http.StatusText(apiErr.StatusCode), apiErr.StatusCode)
		return
	}
	writeError(w, http.StatusBadGateway, err)
}
