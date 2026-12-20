// Package update checks stable GoOrb releases and verifies the Windows asset.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ward-sentry/GoOrb/internal/version"
)

const (
	repository = "https://github.com/ward-sentry/GoOrb"
	LatestURL  = repository + "/releases/latest"
	api        = "https://api.github.com/repos/ward-sentry/GoOrb/releases/latest"
	maxSize    = 64 << 20
)

type Release struct {
	Version string
	size    int64
	digest  string
}

func triple(s string) ([3]int, error) {
	var parts [3]int
	numbers := strings.Split(s, ".")
	if len(numbers) != 3 {
		return parts, errors.New("invalid version")
	}
	for i, number := range numbers {
		n, err := strconv.ParseUint(number, 10, 31)
		if err != nil || strconv.FormatUint(n, 10) != number {
			return parts, errors.New("invalid version")
		}
		parts[i] = int(n)
	}
	return parts, nil
}

func newer(candidate, current string) (bool, error) {
	current, dev := strings.CutSuffix(current, "-dev")
	a, err := triple(candidate)
	if err != nil {
		return false, err
	}
	b, err := triple(current)
	if err != nil {
		return false, err
	}
	cmp := slices.Compare(a[:], b[:])
	return cmp > 0 || cmp == 0 && dev, nil
}

func parse(data []byte, current string) (Release, error) {
	var r struct {
		Tag               string `json:"tag_name"`
		Prerelease, Draft bool
		Assets            []struct {
			Name, State, Digest string
			Size                int64
		}
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return Release{}, err
	}
	if r.Prerelease || r.Draft {
		return Release{}, nil
	}
	v, ok := strings.CutPrefix(r.Tag, "v")
	if !ok {
		return Release{}, errors.New("unexpected release tag")
	}
	if ok, err := newer(v, current); err != nil || !ok {
		return Release{}, err
	}
	for _, file := range r.Assets {
		if file.Name != "GoOrb.exe" || file.State != "uploaded" {
			continue
		}
		sum, ok := strings.CutPrefix(file.Digest, "sha256:")
		raw, err := hex.DecodeString(sum)
		if !ok || err != nil || len(raw) != sha256.Size || file.Size < 1 || file.Size > maxSize {
			return Release{}, errors.New("invalid GoOrb.exe metadata")
		}
		return Release{Version: v, size: file.Size, digest: strings.ToLower(sum)}, nil
	}
	return Release{}, errors.New("release missing GoOrb.exe")
}

// Build the download URL locally. Only accept GitHub's HTTPS asset redirects.
func redirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) > 3 || via[0].URL.Host != "github.com" || u.Scheme != "https" || u.User != nil ||
		(u.Host != "release-assets.githubusercontent.com" && u.Host != "objects.githubusercontent.com") {
		return errors.New("unexpected GitHub redirect")
	}
	return nil
}

func get(ctx context.Context, url string, limit int64, timeout time.Duration) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "GoOrb/"+version.Number+" (+"+repository+")")
	client := http.Client{Timeout: timeout, CheckRedirect: redirect}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub HTTP %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		return nil, errors.New("GitHub response too large")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("GitHub response too large")
	}
	return data, nil
}

func Check(ctx context.Context) (Release, error) {
	data, err := get(ctx, api, 1<<20, 15*time.Second)
	if err != nil {
		return Release{}, err
	}
	return parse(data, version.Number)
}

func (r Release) Download(ctx context.Context) ([]byte, error) {
	if ok, err := newer(r.Version, version.Number); err != nil || !ok || r.size <= 0 || r.size > maxSize {
		return nil, errors.New("invalid update")
	}
	data, err := get(ctx, repository+"/releases/download/v"+r.Version+"/GoOrb.exe", r.size, 2*time.Minute)
	if err != nil {
		return nil, err
	}
	if !r.valid(data) {
		return nil, errors.New("GoOrb.exe size or SHA-256 mismatch")
	}
	return data, nil
}

func (r Release) valid(data []byte) bool {
	return int64(len(data)) == r.size && fmt.Sprintf("%x", sha256.Sum256(data)) == r.digest
}
