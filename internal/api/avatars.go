package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// Pictures are uploaded, or come from the account someone signs in with.
// TimeCodin keeps its own small copy, so looking at a page never tells GitHub or Google who is
// looking, and the page's content policy stays closed. Everyone else gets a
// picture the dashboard draws from their username.

const (
	avatarSize     = 128
	avatarMaxBytes = 2 << 20
	avatarMaxSide  = 1024
	avatarAge      = 24 * time.Hour // how often a sign-in copies it again
	avatarTries    = 3              // for one person in that time
	uploadTries    = 20             // pictures one person may upload in an hour
)

func (s *Server) avatarRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/public/users/{user}/avatar", s.getAvatar)
	mux.HandleFunc("PUT /api/account/picture", s.signedIn(s.putPicture))
	mux.HandleFunc("DELETE /api/account/picture", s.signedIn(s.deletePicture))
}

// putPicture takes the picture itself as the body. The dashboard shrinks it
// first, so a big photo is never sent; scripts have to stay within the limits.
func (s *Server) putPicture(w http.ResponseWriter, r *http.Request, u store.User) {
	if !s.uploads.try(strconv.FormatInt(u.ID, 10)) {
		w.Header().Set("Retry-After", "3600")
		writeErr(w, http.StatusTooManyRequests, "too many pictures, try again in an hour")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, avatarMaxBytes))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeErr(w, http.StatusRequestEntityTooLarge, "Use a picture of up to 2 MB")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, "the picture didn't arrive whole")
		return
	}
	img, err := s.shrinkOne(r.Context(), raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Use a JPEG, PNG or GIF of up to 1024 by 1024 pixels")
		return
	}
	if err := s.store.SetOwnPicture(r.Context(), u.ID, img); err != nil {
		s.fail(w, err, "picture")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deletePicture(w http.ResponseWriter, r *http.Request, u store.User) {
	if err := s.store.DeleteOwnPicture(r.Context(), u.ID); err != nil {
		s.fail(w, err, "picture")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// shrinkOne waits its turn: a picture takes a lot of memory while it is read,
// so one at a time.
func (s *Server) shrinkOne(ctx context.Context, raw []byte) ([]byte, error) {
	select {
	case s.avatarSlot <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.avatarSlot }()
	return shrinkPicture(raw)
}

// getAvatar serves a picture to those who may see it. To anyone else, a
// person without one, a hidden one and nobody at all look the same.
func (s *Server) getAvatar(w http.ResponseWriter, r *http.Request) {
	none := func() { writeErr(w, http.StatusNotFound, "no picture") }
	id, err := s.store.UserIDByUsername(r.Context(), r.PathValue("user"))
	if errors.Is(err, store.ErrNotFound) {
		none()
		return
	}
	if err != nil {
		s.fail(w, err, "picture")
		return
	}
	v, err := s.store.AvatarVersion(r.Context(), id)
	if err != nil {
		s.fail(w, err, "picture")
		return
	}
	if v == 0 {
		none()
		return
	}
	if ok, err := s.store.CanSeeAvatar(r.Context(), s.viewer(r).ID, id); err != nil {
		s.fail(w, err, "picture")
		return
	} else if !ok {
		none()
		return
	}
	a, err := s.store.Avatar(r.Context(), id)
	if err != nil {
		s.fail(w, err, "picture")
		return
	}
	h := w.Header()
	h.Set("Content-Type", http.DetectContentType(a.Image))
	h.Set("Content-Security-Policy", "default-src 'none'")
	// Private: whether it may be seen depends on who asks.
	h.Set("Cache-Control", "private, max-age=3600")
	h.Set("Content-Length", strconv.Itoa(len(a.Image)))
	w.Write(a.Image)
}

// viewer is who is signed in in this browser, or nobody (ID 0). For pages
// that anyone may open and that show a little more to some.
func (s *Server) viewer(r *http.Request) store.User {
	tok := sessionToken(r)
	if tok == "" {
		return store.User{}
	}
	u, err := s.store.UserBySession(r.Context(), tok)
	if err != nil {
		return store.User{}
	}
	return u
}

// copyAvatar fetches someone's picture after they signed in, without making
// them wait for it. A failure only means they keep the picture they had.
func (s *Server) copyAvatar(userID int64, provider, from string) {
	if from == "" || !s.avatarTries.try(strconv.FormatInt(userID, 10)) {
		return
	}
	go func() {
		defer func() {
			// A broken picture must not take the server down.
			if v := recover(); v != nil {
				s.log.Error("copy picture", "provider", provider, "panic", v)
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := s.saveAvatar(ctx, userID, provider, from); err != nil {
			s.log.Warn("copy picture", "provider", provider, "err", err)
		}
	}()
}

func (s *Server) saveAvatar(ctx context.Context, userID int64, provider, from string) error {
	old, err := s.store.Avatar(ctx, userID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err == nil && (old.Provider != provider || time.Since(time.Unix(old.Updated, 0)) < avatarAge) {
		return nil // their own upload, or the first sign-in connected, gives the picture
	}
	u, err := url.Parse(from)
	if err != nil || (u.Scheme != "https" && !s.cfg.ForwardPrivate) {
		return errors.New("picture address is not https")
	}
	// The address comes from outside, so it goes through the client that
	// refuses private networks.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return err
	}
	resp, err := s.forwardClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("picture: %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, avatarMaxBytes+1))
	if err != nil {
		return err
	}
	img, err := s.shrinkOne(ctx, raw)
	if err != nil {
		return err
	}
	return s.store.SetAvatar(ctx, userID, store.Avatar{Provider: provider, Image: img, Updated: time.Now().Unix()})
}

// shrinkPicture reads a JPEG, PNG or GIF and writes its middle square anew
// at avatarSize, so nothing of the file from outside is ever served.
func shrinkPicture(raw []byte) ([]byte, error) {
	if len(raw) > avatarMaxBytes {
		return nil, errors.New("picture is too big")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > avatarMaxSide || cfg.Height > avatarMaxSide {
		return nil, fmt.Errorf("picture is %dx%d", cfg.Width, cfg.Height)
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	left, top := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	out := image.NewRGBA(image.Rect(0, 0, avatarSize, avatarSize))
	for y := range avatarSize {
		for x := range avatarSize {
			// The average of the source pixels this one covers.
			x0, x1 := left+x*side/avatarSize, left+max((x+1)*side/avatarSize, x*side/avatarSize+1)
			y0, y1 := top+y*side/avatarSize, top+max((y+1)*side/avatarSize, y*side/avatarSize+1)
			var r, g, bl, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(sx, sy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(bl / n >> 8), uint8(a / n >> 8)})
		}
	}
	var buf bytes.Buffer
	if out.Opaque() {
		err = jpeg.Encode(&buf, out, &jpeg.Options{Quality: 88})
	} else {
		err = png.Encode(&buf, out)
	}
	return buf.Bytes(), err
}
