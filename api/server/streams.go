package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/hasankaradmir/karga-sdk/api"
	"github.com/hasankaradmir/karga-sdk/internal/wire"
)

// streamed writes a streamed response body. The status is sent with the first byte of the body, so
// an error before it (an unknown release) is answered as any other error, with its kind; an error
// after it goes in trailers, with its kind too.
func (s *Server) streamed(w http.ResponseWriter, contentType string, fn func(io.Writer) (any, error)) {
	started := false
	start := func() {
		if !started {
			started = true
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("Trailer", wire.TrailerError+", "+wire.TrailerCode+", "+wire.TrailerReason+", "+wire.TrailerResult)
			w.WriteHeader(http.StatusOK)
		}
	}
	flusher, _ := w.(http.Flusher)
	out := wire.WriterFunc(func(p []byte) (int, error) {
		start()
		n, err := w.Write(p)
		if flusher != nil {
			flusher.Flush()
		}
		return n, err
	})
	res, err := fn(out)
	if err != nil && !started {
		s.writeError(w, err)
		return
	}
	start()
	if res != nil {
		if b, merr := json.Marshal(res); merr == nil {
			w.Header().Set(wire.TrailerResult, string(b))
		}
	}
	if err != nil {
		code, reason, _ := s.codeOf(err)
		w.Header().Set(wire.TrailerError, s.message(err))
		w.Header().Set(wire.TrailerCode, code)
		w.Header().Set(wire.TrailerReason, string(reason))
	}
}

func (s *Server) logs(w http.ResponseWriter, r *http.Request) {
	var req api.LogsRequest
	if !s.decode(w, r, &req) {
		return
	}
	s.streamed(w, "text/plain", func(out io.Writer) (any, error) {
		err := s.b.Logs(r.Context(), req, out)
		if errors.Is(err, context.Canceled) {
			return nil, nil // the client stopped following
		}
		return nil, err
	})
}

func (s *Server) volumeBackup(w http.ResponseWriter, r *http.Request) {
	var req api.VolumeBackupRequest
	if !s.decode(w, r, &req) {
		return
	}
	s.streamed(w, "application/gzip", func(out io.Writer) (any, error) {
		res, err := s.b.BackupVolume(r.Context(), req, out)
		if res == nil {
			return nil, err
		}
		return res, err
	})
}

// volumeRestore receives the whole backup before it touches the volume, then restores it to the
// end even if the client goes away: a restore cut short would leave the volume half overwritten.
func (s *Server) volumeRestore(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var err error
	flag := func(name string) bool {
		v, ferr := strconv.ParseBool(cmp.Or(q.Get(name), "false"))
		if ferr != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", name, ferr))
		}
		return v
	}
	req := api.VolumeRestoreRequest{Release: q.Get("release"), Volume: q.Get("volume"), Force: flag("force"), Merge: flag("merge"),
		NoRestorePoint: flag("noRestorePoint"), Name: q.Get("name"), Confirmed: flag("confirmed")}
	if err == nil {
		err = validate(req)
	} else {
		err = fmt.Errorf("%w: %w", api.ErrInvalid, err)
	}
	if err != nil {
		s.writeError(w, err)
		return
	}
	f, err := os.CreateTemp(s.opts.TempDir, "karga-restore-")
	if err != nil {
		s.writeError(w, err)
		return
	}
	defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()
	n, err := io.Copy(f, io.LimitReader(r.Body, s.opts.MaxRestore+1))
	if err != nil {
		s.writeError(w, fmt.Errorf("receiving the backup: %w", err))
		return
	}
	if n > s.opts.MaxRestore {
		s.writeError(w, fmt.Errorf("%w: the backup is larger than %d bytes", api.ErrInvalid, s.opts.MaxRestore))
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		s.writeError(w, err)
		return
	}
	s.progressed(w, r, func(ctx context.Context, progress func(api.Event)) (deployLine, error) {
		res, err := s.b.RestoreVolume(ctx, req, f, progress)
		return deployLine{Volume: res}, err
	})
}

// volumeUndoRestore puts back a volume's restore point, to the end even if the client goes away.
func (s *Server) volumeUndoRestore(w http.ResponseWriter, r *http.Request) {
	var req api.VolumeUndoRestoreRequest
	if !s.decode(w, r, &req) { // decode validates req
		return
	}
	s.progressed(w, r, func(ctx context.Context, progress func(api.Event)) (deployLine, error) {
		res, err := s.b.UndoRestoreVolume(ctx, req, progress)
		return deployLine{Volume: res}, err
	})
}
