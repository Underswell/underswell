package prep

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"underswell/internal/toolchain"
)

// toolGetter gives the tools fetch's one GET: the URL and every redirect are checked by d.Allows, at most four
// redirects are followed, the answer must be 200 and its body is copied to w within limit bytes.
func toolGetter(ctx context.Context, c *http.Client, d toolchain.Dist) func(u string, w io.Writer, limit int64) error {
	cc := *c
	cc.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 {
			return errors.New("too many redirects")
		}
		return d.Allows(r.URL.String())
	}
	return func(u string, w io.Writer, limit int64) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err == nil {
			err = d.Allows(u)
		}
		if err != nil {
			return err
		}
		resp, err := cc.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return errors.New(u + " answered " + strconv.Itoa(resp.StatusCode))
		}
		if n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1)); err != nil || n > limit {
			return errors.New(u + " could not be read whole within its bound")
		}
		return nil
	}
}

// StreamTool is the fetcher's half of the tools step: through c it fetches the publisher's checksum file, which d
// must be able to read, then the archive, and writes to w the length of the checksum file, a newline, the file and
// the archive, the frame a toolSink takes. It checks nothing of the archive.
func StreamTool(ctx context.Context, c *http.Client, d toolchain.Dist, w io.Writer) error {
	get := toolGetter(ctx, c, d)
	var sum bytes.Buffer
	if err := get(d.SumURL, &sum, 4096); err != nil {
		return err
	}
	if _, err := toolchain.ParseSum(d, sum.Bytes()); err != nil {
		return err
	}
	if _, err := io.WriteString(w, strconv.Itoa(sum.Len())+string(rune(10))); err != nil {
		return err
	}
	if _, err := w.Write(sum.Bytes()); err != nil {
		return err
	}
	return get(d.URL, w, maxDist)
}
