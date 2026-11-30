// The isolated HTTPS fixture forwards only to its own starter container.
package main

import (
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
	"time"
)

func main() {
	addr := flag.String("listen", ":8443", "local TLS listener")
	dropDraftReply := flag.Bool("drop-draft-reply", false, "discard the first committed draft edit response")
	flag.Parse()
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(&url.URL{Scheme: "http", Host: "admin:8080"})
		r.Out.Host = r.In.Host
		peer, _, err := net.SplitHostPort(r.In.RemoteAddr)
		if err != nil {
			return
		}
		r.Out.Header.Set("X-Real-IP", peer)
		r.Out.Header.Set("X-Forwarded-Proto", "https")
	}}
	if *dropDraftReply {
		var dropped atomic.Bool
		proxy.ModifyResponse = func(response *http.Response) error {
			if response.Request.Method == http.MethodPost && response.Request.URL.Path == "/agent/products-edit-draft/execute" &&
				response.StatusCode == http.StatusOK && dropped.CompareAndSwap(false, true) {
				return errors.New("fixture dropped the first committed draft edit response")
			}
			return nil
		}
	}
	server := http.Server{Addr: *addr, Handler: proxy, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServeTLS("/qa/leaf.pem", "/qa/leaf.key"))
}
