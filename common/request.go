package common

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// HTTPRequest is a serializable version of http.Request ( with only usefull fields )
type HTTPRequest struct {
	Method        string
	URL           string
	Header        map[string][]string
	ContentLength int64
}

// SerializeHTTPRequest create a new HTTPRequest from a http.Request
func SerializeHTTPRequest(req *http.Request) (r *HTTPRequest) {
	r = new(HTTPRequest)
	r.URL = req.URL.String()
	r.Method = req.Method
	r.Header = req.Header
	r.ContentLength = req.ContentLength
	return
}

// UnserializeHTTPRequest create a new http.Request from a HTTPRequest
func UnserializeHTTPRequest(req *HTTPRequest) (r *http.Request, err error) {
	r = new(http.Request)
	r.Method = req.Method
	r.URL, err = url.Parse(req.URL)
	if err != nil {
		return
	}
	r.Header = req.Header
	r.ContentLength = req.ContentLength
	return
}

// for webdav
type request struct {
	method      string
	path        string
	destination string
}

func NewRequest(r *http.Request, prefix string) (*request, error) {
	ctx := &request{
		method: r.Method,
	}

	if destination := r.Header.Get("Destination"); destination != "" {
		u, err := url.Parse(destination)
		if err != nil {
			return nil, errors.New("invalid destination header")
		}

		if prefix != "" {
			destination = strings.TrimPrefix(u.Path, prefix)
			if len(destination) >= len(u.Path) {
				return nil, errors.New("invalid url prefix")
			}
		}

		if !strings.HasPrefix(destination, "/") {
			destination = "/" + destination
		}

		ctx.destination = destination
	}

	path := r.URL.Path

	if prefix != "" {
		path = strings.TrimPrefix(r.URL.Path, prefix)
		if len(path) >= len(r.URL.Path) {
			return nil, errors.New("invalid url prefix")
		}
	}

	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	ctx.path = path

	return ctx, nil
}
