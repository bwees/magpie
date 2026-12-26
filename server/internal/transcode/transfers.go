package transcode

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/config"
	"magpie/internal/transcode/api"
	"magpie/internal/transcode/api/agentproto"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

const (
	pathJobID = "id"

	stagingDirPerm  = 0o755
	stagingFilePerm = 0o644

	// TransferIdleTimeout cuts a transfer that moves no bytes for this long, so a dead agent's connection
	// gives back its handler and transfer slot.
	TransferIdleTimeout = 2 * time.Minute
)

var (
	errTransferBusy = &apperr.Error{
		Kind: apperr.KindUnavailable, Code: "transfer_cap_full", Message: "the server is at its transfer cap; retry later", RetryAfter: RetryAfter,
	}
	errUploadOffset   = apperr.New(apperr.KindConflict, "upload_offset_mismatch", "the server has a different offset")
	errDigestMismatch = apperr.New(apperr.KindInvalid, "upload_digest_mismatch",
		"the output doesn't match "+agentproto.HeaderContentDigest+"; upload it again from offset 0")
)

// uploadMalformed is a 400, because an agent answers a 422 with a new upload from offset 0.
func uploadMalformed(format string, args ...any) error {
	return &web.Problem{Status: http.StatusBadRequest, Code: "upload_malformed", Detail: fmt.Sprintf(format, args...)}
}

// Transfers serves the agent byte endpoints: a job's source, and the resumable upload of its output.
// Every request must come from the agent the job is leased to.
type Transfers struct {
	service  *JobService
	gate     *TransferGate
	secret   gusset.Secret
	lifetime *Lifetime
	idle     time.Duration
}

func NewTransfers(service *JobService, gate *TransferGate, c config.Config, lifetime *Lifetime) *Transfers {
	return &Transfers{service: service, gate: gate, secret: c.AgentSecret, lifetime: lifetime, idle: TransferIdleTimeout}
}

// RegisterRoutes makes the routes public, because an agent presents the shared secret and not a session.
func (t *Transfers) RegisterRoutes(r *web.Router) {
	const id = "{" + pathJobID + "}"
	r.Handle("GET "+agentproto.SourcePath(id), handler(t.serveSource), web.Route{Access: web.Public()})
	r.Handle("HEAD "+agentproto.OutputPath(id), handler(t.outputOffset), web.Route{Access: web.Public()})
	r.Handle("PUT "+agentproto.OutputPath(id), handler(t.putOutput), web.Route{Access: web.Public()})
}

func handler(serve func(w http.ResponseWriter, r *http.Request) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := serve(w, r); err != nil {
			web.WriteError(w, r, err)
		}
	})
}

// leased authenticates the agent and returns the job leased to it.
func (t *Transfers) leased(r *http.Request) (domain.AgentID, jobRow, error) {
	agent, err := authenticateAgent(r, t.secret)
	if err != nil {
		return "", jobRow{}, err
	}
	row, err := t.service.LeasedJob(r.Context(), agent, domain.JobID(r.PathValue(pathJobID)))
	return agent, row, err
}

// acquire takes a transfer slot, or returns errTransferBusy.
func (t *Transfers) acquire(ctx context.Context, h TransferHolder, rank TransferRank) error {
	capacity, err := t.service.TransferCap(ctx)
	if err == nil && !t.gate.Acquire(h, rank, capacity) {
		return errTransferBusy
	}
	return err
}

// serveSource sends the job's source read-only, with a strong ETag so a resumed download fails instead
// of splicing two different files. A direct-read agent keeps its slot until it moves on to uploading.
func (t *Transfers) serveSource(w http.ResponseWriter, r *http.Request) error {
	agent, row, err := t.leased(r)
	if err != nil {
		return err
	}
	source, err := t.service.SourceOf(r.Context(), row)
	if errors.Is(err, libraryapi.ErrNotFound) {
		return ErrNotLeased
	}
	if err != nil {
		return err
	}
	file, err := os.Open(source.Path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	info, err := t.service.deps.Files.Stat(source.Path)
	if err != nil {
		return err
	}
	mode, err := t.service.TransferMode(r.Context(), agent)
	if err != nil {
		return err
	}

	holder := TransferHolder{Job: row.ID, Direction: DirectionSource}
	rank := RankDownload
	if row.Prefetch {
		rank = RankPrefetch
	}
	if err := t.acquire(r.Context(), holder, rank); err != nil {
		return err
	}
	if mode != api.TransferDirectRead {
		defer t.gate.Release(holder)
	}

	ctx, cancel := t.lifetime.Bind(w, r)
	defer cancel()
	w.Header().Set("ETag", info.ETag())
	counted := &countingWriter{ResponseWriter: w, deadline: t.idleDeadline(ctx, http.NewResponseController(w).SetWriteDeadline)}
	started := time.Now()
	http.ServeContent(counted, r.WithContext(ctx), filepath.Base(source.Path), info.ModTime, file)
	t.observe(ctx, agent, counted.written, started)
	return nil
}

func (t *Transfers) observe(ctx context.Context, agent domain.AgentID, written int64, started time.Time) {
	err := t.service.ObserveTransfer(context.WithoutCancel(ctx), agent, written, time.Since(started))
	if err != nil {
		slog.WarnContext(ctx, "transcode: recording transfer speed", "agent", agent, "error", err)
	}
}

// outputOffset answers HEAD with the bytes of the output the server has committed.
func (t *Transfers) outputOffset(w http.ResponseWriter, r *http.Request) error {
	_, row, err := t.leased(r)
	if err != nil {
		return err
	}
	committed, err := committedBytes(row.StagingPath)
	if err != nil {
		return err
	}
	w.Header().Set(agentproto.HeaderUploadOffset, strconv.FormatInt(committed, 10))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func committedBytes(path string) (int64, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// upload is a PUT's position in the whole output.
type upload struct {
	offset, length int64
	complete       bool
	digest         []byte
}

func parseUpload(h http.Header) (upload, error) {
	offset, err := strconv.ParseInt(h.Get(agentproto.HeaderUploadOffset), 10, 64)
	if err != nil || offset < 0 {
		return upload{}, uploadMalformed("%s must be a byte offset", agentproto.HeaderUploadOffset)
	}
	length, err := strconv.ParseInt(h.Get(agentproto.HeaderUploadLength), 10, 64)
	if err != nil || length < offset {
		return upload{}, uploadMalformed("%s must be the output size", agentproto.HeaderUploadLength)
	}
	u := upload{offset: offset, length: length, complete: h.Get(agentproto.HeaderUploadComplete) == agentproto.UploadCompleteTrue}
	if !u.complete {
		return u, nil
	}
	encoded, ok := strings.CutPrefix(h.Get(agentproto.HeaderContentDigest), agentproto.DigestSHA256Prefix)
	encoded, suffixed := strings.CutSuffix(encoded, agentproto.DigestSuffix)
	digest, err := base64.StdEncoding.DecodeString(encoded)
	if !ok || !suffixed || err != nil || len(digest) != sha256.Size {
		return upload{}, uploadMalformed("the last chunk needs %s: %s<base64>%s", agentproto.HeaderContentDigest, agentproto.DigestSHA256Prefix, agentproto.DigestSuffix)
	}
	u.digest = digest
	return u, nil
}

// putOutput writes a chunk at Upload-Offset into the staging dir. The last chunk carries the digest of
// the whole output: a match records the upload, a mismatch empties the staged file so the agent starts
// over.
func (t *Transfers) putOutput(w http.ResponseWriter, r *http.Request) error {
	agent, row, err := t.leased(r)
	if err != nil {
		return err
	}
	chunk, err := parseUpload(r.Header)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(row.StagingPath), stagingDirPerm); err != nil {
		return err
	}
	file, err := os.OpenFile(row.StagingPath, os.O_WRONLY|os.O_CREATE, stagingFilePerm)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if committed := info.Size(); committed != chunk.offset {
		w.Header().Set(agentproto.HeaderUploadOffset, strconv.FormatInt(committed, 10))
		return errUploadOffset.With("the server has %d bytes", committed)
	}

	holder := TransferHolder{Job: row.ID, Direction: DirectionOutput}
	if err := t.acquire(r.Context(), holder, RankUpload); err != nil {
		return err
	}
	defer t.gate.Release(holder)

	ctx, cancel := t.lifetime.Bind(w, r)
	defer cancel()
	started := time.Now()
	body := contextReader{deadline: t.idleDeadline(ctx, http.NewResponseController(w).SetReadDeadline), r: r.Body}
	written, err := t.write(file, body, chunk)
	t.observe(ctx, agent, written, started)
	if err != nil {
		return err
	}
	if chunk.complete {
		if err := t.complete(ctx, agent, row, file, chunk); err != nil {
			return err
		}
	}
	w.Header().Set(agentproto.HeaderUploadOffset, strconv.FormatInt(chunk.offset+written, 10))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// write appends the body at the chunk's offset and flushes it, keeping what arrived if the body breaks
// off so the agent can resume from there.
func (t *Transfers) write(file *os.File, body io.Reader, chunk upload) (int64, error) {
	if _, err := file.Seek(chunk.offset, io.SeekStart); err != nil {
		return 0, err
	}
	limit := chunk.length - chunk.offset
	written, err := io.Copy(file, io.LimitReader(body, limit+1))
	if syncErr := file.Sync(); syncErr != nil {
		err = errors.Join(err, syncErr)
	}
	if err != nil {
		return written, err
	}
	if written > limit {
		if err := file.Truncate(chunk.length); err != nil {
			return limit, err
		}
		return limit, uploadMalformed("the body runs past %s", agentproto.HeaderUploadLength)
	}
	if chunk.complete && chunk.offset+written != chunk.length {
		return written, uploadMalformed("the last chunk ends before %s", agentproto.HeaderUploadLength)
	}
	return written, nil
}

func (t *Transfers) complete(ctx context.Context, agent domain.AgentID, row jobRow, file *os.File, chunk upload) error {
	sum, err := digestOf(row.StagingPath)
	if err != nil {
		return err
	}
	if !bytes.Equal(sum, chunk.digest) {
		if err := file.Truncate(0); err != nil {
			return err
		}
		return errDigestMismatch
	}
	return t.service.RecordUpload(context.WithoutCancel(ctx), agent, row.ID, hex.EncodeToString(sum), chunk.length)
}

func digestOf(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return nil, err
	}
	return hash.Sum(nil), nil
}

// idleDeadline gives each read or write of a transfer idle to make progress, through set, and starts
// none once ctx has ended.
type idleDeadline struct {
	ctx  context.Context
	set  func(time.Time) error
	idle time.Duration
}

func (t *Transfers) idleDeadline(ctx context.Context, set func(time.Time) error) idleDeadline {
	return idleDeadline{ctx: ctx, set: set, idle: t.idle}
}

func (d idleDeadline) next() error {
	_ = d.set(time.Now().Add(d.idle))
	// Checked after setting, so the deadline Bind sets as the lifetime ends is never pushed back out.
	if err := d.ctx.Err(); err != nil {
		_ = d.set(time.Now())
		return err
	}
	return nil
}

// countingWriter stops a download when its context ends or it stops moving, and counts what it sent.
type countingWriter struct {
	http.ResponseWriter
	deadline idleDeadline
	written  int64
}

func (w *countingWriter) Write(p []byte) (int, error) {
	if err := w.deadline.next(); err != nil {
		return 0, err
	}
	n, err := w.ResponseWriter.Write(p)
	w.written += int64(n)
	return n, err
}

func (w *countingWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// contextReader stops an upload when its context ends or it stops moving.
type contextReader struct {
	deadline idleDeadline
	r        io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.deadline.next(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
