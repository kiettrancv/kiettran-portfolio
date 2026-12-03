package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"kiettran.site/portfolio/internal/content"
)

type Asset struct {
	ID, MIME, Title, Alt, Caption string
	Size                          int64
	Width, Height, Uses           int
	Public                        bool
}

type Library struct {
	DB         *sql.DB
	Dir        string
	Limit      int64
	processing chan struct{}
}

var idPattern = regexp.MustCompile("^[0-9a-f]{32}$")

func New(db *sql.DB, dir string, limit int64) (*Library, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Library{DB: db, Dir: dir, Limit: limit, processing: make(chan struct{}, 1)}, nil
}

type scanner interface{ Scan(...any) error }

func read(row scanner) (Asset, error) {
	var a Asset
	err := row.Scan(&a.ID, &a.MIME, &a.Title, &a.Alt, &a.Caption, &a.Size, &a.Width, &a.Height, &a.Public, &a.Uses)
	return a, err
}

const columns = `a.id,a.mime,a.title,a.alt,a.caption,a.size,a.width,a.height,a.public,
	(SELECT count(DISTINCT record_id) FROM record_media WHERE media_id=a.id)`

func (l *Library) List(ctx context.Context) ([]Asset, error) {
	rows, err := l.DB.QueryContext(ctx, "SELECT "+columns+" FROM media_assets a ORDER BY a.created DESC,a.id LIMIT 1000")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var assets []Asset
	for rows.Next() {
		a, err := read(rows)
		if err != nil {
			return nil, err
		}
		assets = append(assets, a)
	}
	return assets, rows.Err()
}

func (l *Library) Get(ctx context.Context, id string, public bool) (Asset, error) {
	if !idPattern.MatchString(id) {
		return Asset{}, sql.ErrNoRows
	}
	q := "SELECT " + columns + " FROM media_assets a WHERE a.id=?"
	if public {
		q += ` AND a.public=1 AND EXISTS (
			SELECT 1 FROM record_media rm JOIN published_snapshots p ON p.record_id=rm.record_id
			WHERE rm.media_id=a.id AND rm.scope='published' AND p.locale='en'
			  AND (p.kind<>'resume' OR json_extract(p.payload,'$.Fields.current')='true')
			  AND (p.kind<>'notes' OR EXISTS (
			    SELECT 1 FROM published_snapshots settings WHERE settings.kind='settings'
			    AND settings.locale='en' AND settings.slug='site'
			    AND json_extract(settings.payload,'$.Fields.notes_enabled')='true'
			  ))
		)`
	}
	return read(l.DB.QueryRowContext(ctx, q, id))
}

func (l *Library) Upload(ctx context.Context, title string, in io.Reader) (Asset, error) {
	select {
	case l.processing <- struct{}{}:
		defer func() { <-l.processing }()
	default:
		return Asset{}, fmt.Errorf("An upload is already being processed. Try again in a moment.")
	}
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 200 {
		return Asset{}, fmt.Errorf("Enter a file title up to 200 characters.")
	}
	data, err := io.ReadAll(io.LimitReader(in, l.Limit+1))
	if err != nil {
		return Asset{}, err
	}
	if int64(len(data)) > l.Limit || len(data) == 0 {
		return Asset{}, fmt.Errorf("The file is empty or exceeds the upload limit.")
	}
	a := Asset{Title: title}
	var rawID [16]byte
	if _, err := rand.Read(rawID[:]); err != nil {
		return a, err
	}
	a.ID = hex.EncodeToString(rawID[:])
	file, err := os.CreateTemp(l.Dir, ".upload-")
	if err != nil {
		return a, err
	}
	defer os.Remove(file.Name())
	if http.DetectContentType(data) == "application/pdf" && bytes.Contains(data[max(0, len(data)-2048):], []byte("%%EOF")) {
		a.MIME = "application/pdf"
		_, err = file.Write(data)
	} else {
		err = convertImage(&a, data, file)
	}
	if err != nil {
		file.Close()
		return a, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return a, err
	}
	a.Size = info.Size()
	if a.Size > l.Limit {
		file.Close()
		return a, fmt.Errorf("The optimized file exceeds the upload limit.")
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return a, err
	}
	if err := file.Close(); err != nil {
		return a, err
	}
	path := filepath.Join(l.Dir, a.ID)
	if err := os.Rename(file.Name(), path); err != nil {
		return a, err
	}
	tx, err := l.DB.BeginTx(ctx, nil)
	if err == nil {
		defer tx.Rollback()
		_, err = tx.ExecContext(ctx, `INSERT INTO media_assets(id,mime,title,size,width,height,created) VALUES(?,?,?,?,?,?,?)`,
			a.ID, a.MIME, a.Title, a.Size, a.Width, a.Height, time.Now().Unix())
		if err == nil {
			err = content.Audit(ctx, tx, "media.upload", a.ID)
		}
		if err == nil {
			err = tx.Commit()
		}
	}
	if err != nil {
		os.Remove(path)
	}
	return a, err
}

func convertImage(a *Asset, data []byte, out io.Writer) error {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg" && format != "webp") {
		return fmt.Errorf("Upload a valid PNG, JPEG, WebP, or PDF.")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 6000 || cfg.Height > 6000 || int64(cfg.Width)*int64(cfg.Height) > 12000000 {
		return fmt.Errorf("Images must be at most 6000 pixels per side and 12 megapixels.")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("The image could not be decoded.")
	}
	a.Width, a.Height = cfg.Width, cfg.Height
	if longest := max(cfg.Width, cfg.Height); longest > 2400 {
		a.Width, a.Height = max(1, cfg.Width*2400/longest), max(1, cfg.Height*2400/longest)
		scaled := image.NewNRGBA(image.Rect(0, 0, a.Width, a.Height))
		draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = scaled
	}
	if opaque, ok := img.(interface{ Opaque() bool }); ok && opaque.Opaque() || format == "jpeg" {
		a.MIME = "image/jpeg"
		return jpeg.Encode(out, img, &jpeg.Options{Quality: 83})
	}
	a.MIME = "image/png"
	return (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(out, img)
}

func (l *Library) Update(ctx context.Context, id, title, alt, caption string, public bool) error {
	if strings.TrimSpace(title) == "" || len(title) > 200 || len(alt) > 500 || len(caption) > 800 {
		return fmt.Errorf("Enter a file title, alternative text up to 500 bytes, and a caption up to 800 bytes.")
	}
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE media_assets SET title=?,alt=?,caption=?,public=? WHERE id=?", title, alt, caption, public, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return content.ErrMissing
	}
	if err := content.Audit(ctx, tx, "media.update", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (l *Library) Delete(ctx context.Context, id string) error {
	if !idPattern.MatchString(id) {
		return content.ErrMissing
	}
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var used int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM record_media WHERE media_id=?", id).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("This file is referenced by content or revision history.")
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM media_assets WHERE id=?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return content.ErrMissing
	}
	if err := content.Audit(ctx, tx, "media.delete", id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	err = os.Remove(filepath.Join(l.Dir, id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (l *Library) Serve(w http.ResponseWriter, r *http.Request, id string, public bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, err := l.Get(r.Context(), id, public)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(l.Dir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	info, err := root.Lstat(a.ID)
	if err != nil || !info.Mode().IsRegular() || info.Size() != a.Size {
		http.NotFound(w, r)
		return
	}
	file, err := root.Open(a.ID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", a.MIME)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if public {
		w.Header().Set("Cache-Control", "public, no-cache")
		w.Header().Set("ETag", `"`+a.ID+`"`)
	}
	if a.MIME == "application/pdf" {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "portfolio-document.pdf"}))
	}
	http.ServeContent(w, r, a.ID, time.Time{}, file)
}
