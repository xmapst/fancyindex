package internal

import (
	"net/http"

	"github.com/xmapst/fancyindex"
)

// Handler validates the mounts and directory authorization rules.
func (conf Config) Handler() (http.Handler, error) {
	return fancyindex.NewFileServer(conf.Mounts, conf.Auth)
}
