package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/hasankaradmir/karga-sdk/internal/wire"
)

// download copies a streamed response to w and returns the error the server put in its trailer,
// and its trailers (a result, for some).
func (c *Client) download(ctx context.Context, path string, in any, w io.Writer) (http.Header, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, path, bytes.NewReader(body), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if _, err := io.Copy(w, resp.Body); err != nil {
		if ctx.Err() != nil {
			return nil, nil // the caller stopped (e.g. logs -f interrupted)
		}
		return nil, transportErr(ctx, err)
	}
	if msg := resp.Trailer.Get(wire.TrailerError); msg != "" {
		return resp.Trailer, remote(msg, resp.Trailer.Get(wire.TrailerCode), Reason(resp.Trailer.Get(wire.TrailerReason)))
	}
	return resp.Trailer, nil
}

// Logs implements Backend.
func (c *Client) Logs(ctx context.Context, req LogsRequest, w io.Writer) error {
	_, err := c.download(ctx, "/v1/release/logs", req, w)
	return err
}

// BackupVolume implements Backend. A copy that is complete comes with its result, also when the
// workloads did not get ready again (ErrNotReady); one the caller stopped returns ErrDetached.
func (c *Client) BackupVolume(ctx context.Context, req VolumeBackupRequest, w io.Writer) (*VolumeResult, error) {
	trailer, err := c.download(ctx, "/v1/volume/backup", req, w)
	if err == nil && trailer == nil { // the caller stopped: the file is cut short
		return nil, fmt.Errorf("%w: %w", ErrDetached, ctx.Err())
	}
	var res *VolumeResult
	if raw := trailer.Get(wire.TrailerResult); raw != "" {
		res = new(VolumeResult)
		if jerr := json.Unmarshal([]byte(raw), res); jerr != nil {
			return nil, errors.Join(err, fmt.Errorf("karga-server: result: %w", jerr))
		}
	}
	return res, err
}

// RestoreVolume implements Backend.
func (c *Client) RestoreVolume(ctx context.Context, req VolumeRestoreRequest, r io.Reader, progress func(Event)) (*VolumeResult, error) {
	q := url.Values{"release": {req.Release}, "volume": {req.Volume}, "name": {req.Name}, "force": {strconv.FormatBool(req.Force)},
		"merge": {strconv.FormatBool(req.Merge)}, "noRestorePoint": {strconv.FormatBool(req.NoRestorePoint)},
		"confirmed": {strconv.FormatBool(req.Confirmed)}}
	resp, err := c.post(ctx, "/v1/volume/restore?"+q.Encode(), r, http.Header{"Content-Type": {"application/gzip"}})
	if err != nil {
		return nil, err
	}
	line, err := c.follow(resp, progress)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%w: %w", ErrDetached, ctx.Err())
	}
	return line.Volume, err
}

// UndoRestoreVolume implements Backend.
func (c *Client) UndoRestoreVolume(ctx context.Context, req VolumeUndoRestoreRequest, progress func(Event)) (*VolumeResult, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, "/v1/volume/undo-restore", bytes.NewReader(body), nil)
	if err != nil {
		return nil, err
	}
	line, err := c.follow(resp, progress)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%w: %w", ErrDetached, ctx.Err())
	}
	return line.Volume, err
}
